import contextlib
import csv
import io
import os
import tempfile
import unittest
from unittest.mock import patch

import middleware_count as mw


class InventoryTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(temp.name)
        self.commands = []
        self.failed = set()
        self.denied = set()

    def inventory(self):
        with open("masters.csv", "w", newline="", encoding="utf-8-sig") as f:
            writer = csv.writer(f)
            writer.writerow(mw.COLUMNS)
            writer.writerow(["dbs", "node1", "22", "alice", "", "", "", "", "", "/etc/kubernetes/admin.conf", ""])
            writer.writerow(["dbs", "node2", "23", "bob"])
            writer.writerow(["mw", "node3", "24", "carol", "", "jump", "2222", "ops"])

    def remote(self, cmd, timeout, env):
        host = cmd[-2].split("@")[1]
        remote = cmd[-1]
        self.commands.append((host, remote, cmd))
        if host in self.failed:
            return 255, "", "connection refused"
        if "get-contexts" in remote:
            return 0, "kubernetes-admin@kubernetes", ""
        if "get namespace kube-system" in remote:
            return 0, "uid-mw" if host == "node3" else "uid-dbs", ""
        if "version -o" in remote:
            return 0, "{}", ""
        if "api-resources" in remote:
            return 0, "namespaces\nkafkaclusters.kafka.middleware.hc.cn\n", ""
        if "get statefulsets.apps" in remote or "get deployments.apps" in remote:
            return 0, "", ""
        if "get kafkaclusters.kafka.middleware.hc.cn" in remote:
            if host in self.denied:
                return 1, "", "is forbidden"
            return 0, "test\tone\n", ""
        raise AssertionError(remote)

    def execute(self):
        self.inventory()
        params = dict(master_file="masters.csv", namespaces="test")
        with patch.dict(os.environ, {}, clear=True), patch.object(mw, "PARAMS", params, create=True), \
                patch.object(mw.shutil, "which", return_value="/usr/bin/ssh"), \
                patch.object(mw, "_run", side_effect=self.remote), contextlib.redirect_stdout(io.StringIO()):
            code = mw.main()
        def read(name):
            with open(name, encoding="utf-8-sig") as f:
                return list(csv.reader(f))
        self.assertEqual(set(os.listdir(".")), {"masters.csv", "middleware_count.csv"})
        return code, read("middleware_count.csv")

    def test_duplicate_uid_and_same_context(self):
        code, summary = self.execute()
        self.assertEqual(code, 0)
        self.assertEqual(summary[-1][summary[0].index("合计")], "2")
        self.assertEqual([r[0] for r in summary[1:]], ["dbs", "mw", "总计"])
        self.assertTrue(any("--kubeconfig /etc/kubernetes/admin.conf" in r for h, r, _ in self.commands if h == "node1"))
        self.assertFalse(any("get kafkaclusters" in r for h, r, _ in self.commands if h == "node2"))
        for h, remote, cmd in self.commands:
            if h == "node3":
                self.assertIn("ops@jump", " ".join(cmd))
                self.assertIn("carol@node3", cmd)
            self.assertNotIn("secret", remote.lower())

    def test_partial_retry_without_duplicate(self):
        self.denied.add("node1")
        code, summary = self.execute()
        self.assertEqual((code, summary[-1][summary[0].index("合计")]), (0, "2"))

    def test_unreachable(self):
        self.failed.add("node3")
        code, summary = self.execute()
        self.assertEqual((code, summary[-1][summary[0].index("合计")]), (2, "1"))

    def test_permission_gap(self):
        self.denied.add("node3")
        code, summary = self.execute()
        self.assertEqual(code, 2)
        self.assertEqual(summary[2][summary[0].index("Kafka")], "0*")

    def test_excel_encodings_and_independent_passwords(self):
        for enc in ("gbk", "utf-8-sig", "utf-16"):
            with open("masters.csv", "w", newline="", encoding=enc) as f:
                writer = csv.writer(f, delimiter="\t" if enc == "utf-16" else ",")
                writer.writerow(["集群", "Master", "账号", "密码", "部署机", "部署机密码"])
                writer.writerow(["测试", "master", "root", " test,one ", "jump", "test-two"])
            os.chmod("masters.csv", 0o600)
            hosts = mw.load_masters("masters.csv", "ops", 22)
            with patch.object(mw.shutil, "which", return_value=None), patch.object(mw, "_run") as run:
                conn = mw._build_ssh_conns(hosts, "", "/fallback")[0]
                mw._ssh_run(conn, ["kubectl", "version"], 5)
                cmd = run.call_args[0][0]
                env = run.call_args[1]["env"]
                self.assertEqual(env["MWC_SSH_PASSWORD"], " test,one ")
                self.assertEqual(env["MWC_JUMP_PASSWORD"], "test-two")
                self.assertIn("root@master", cmd)
                self.assertNotIn("test-two", str(cmd))
                self.assertNotIn("test,one", str(cmd))
                self.assertNotIn("/fallback", cmd)
                self.assertIn("jump.sh", str(cmd))

    def test_public_password_file_blocked(self):
        with open("masters.csv", "w", encoding="gbk") as f:
            f.write("集群,Master,密码\nA,node1,example\n")
        with patch.object(mw.os, "name", "posix"), patch.object(mw.os, "fstat") as st:
            st.return_value.st_mode = 0o644
            with self.assertRaisesRegex(ValueError, "600"):
                mw.load_masters("masters.csv", "root", 22)

    def test_postgres_ownership_and_exclusions(self):
        def pg(name, kind="", owner="", image="postgres", ns="biz"):
            return ("statefulsets", (ns, name, kind, owner, "registry:5000/" + image + ":15", "app"))

        def count(workloads, cr=()):
            results = {("PostgreSQL", "postgresql.cnpg.io", "clusters", True): ("ok", cr, "")}
            types = mw.merge_inventory(results, workloads, [])
            return next(row["count"] for row in types if row["name"] == "PostgreSQL")

        for kind in ["PostgresCluster", "PostgreSQLCluster", "PgsqlCluster", "PGCluster"]:
            with self.subTest(kind=kind):
                pair = [pg("orders-primary", kind, "orders"), pg("orders-replica", kind, "orders")]
                self.assertEqual(count(pair), 1)
                self.assertEqual(count(pair, [("biz", "orders")]), 1)
                self.assertEqual(count([pg("orders", kind, "orders", "custom-image")]), 1)
        self.assertEqual(count([pg("orders", image="pgsql")]), 1)
        self.assertEqual(count([pg("orders", ns="monitoring")]), 0)
        self.assertEqual(count([pg("pg-exporter", image="postgres")]), 0)
        self.assertEqual(count([pg("orders-primary"), pg("orders-standby-1")], [("biz", "orders")]), 1)
        self.assertEqual(count([pg("orders-primary"), pg("orders-standby-1")]), 2)
        self.assertEqual(count([pg("orders-primary", ns="other")], [("biz", "orders")]), 2)
        self.assertEqual(count([pg("orders-primary")], [("biz", "orders"), ("biz", "orders-primary")]), 2)
        with patch.dict(os.environ, {"exclude_instances": "biz/orders"}):
            self.assertEqual(count([pg("orders-primary")], [("biz", "orders")]), 0)

    def test_pg_business_total(self):
        items = [("biz-a", f"pg-example-{i}") for i in (10, 13, 14, 15, 4, 7)]
        items.extend(("biz-b", f"pg-example-{i}-new") for i in (1, 2, 3, 5, 6))
        items.extend([("biz-c", "pgsql-example"),
                      ("biz-d", "postgresql-example"),
                      ("baseline", "baseline-checker-pg"), ("harbor-system", "harbor-database")])
        results = {("PostgreSQL", "acid.zalan.do", "postgresqls", True): ("ok", items, "")}
        workloads = [("statefulsets", (ns, name, "postgresql", name, "spilo", "postgres")) for ns, name in items]
        def count():
            return next(t["count"] for t in mw.merge_inventory(results, workloads, []) if t["name"] == "PostgreSQL")
        with patch.dict(os.environ, {}, clear=True):
            self.assertEqual(count(), 13)
            with patch.dict(os.environ, {"business_namespaces": "baseline"}):
                self.assertEqual(count(), 14)
            items.append(("baseline", "another-app"))
            self.assertEqual(count(), 14)

    def test_postgres_resource_discovery(self):
        target = {"label": "demo", "ssh": True, "kubeconfig": "", "context": ""}
        resources = "namespaces\npgsqlclusters.example.test\npostgresclusters.postgres-operator.crunchydata.com\npgbackups.example.test"
        with patch.object(mw, "check_cluster", return_value=(True, "")), \
                patch.object(mw, "_run_kubectl", return_value=(0, resources, "")), \
                patch.object(mw, "workload_rows", return_value=[]), \
                patch.object(mw, "fetch_cr", return_value=("ok", [], "")) as fetch:
            mw.collect_cluster(target, [], 5)
        queries = [call[0][2] for call in fetch.call_args_list]
        self.assertEqual(queries.count("postgresclusters"), 1)
        self.assertEqual(queries.count("pgsqlclusters"), 1)
        self.assertNotIn("pgbackups", queries)

    def test_business_mongo(self):
        def workload(ns, name, image="mongo"):
            return ("statefulsets", (ns, name, "", "", image, ""))
        rows = [workload("gdc-gls-middleware-t-1", "mongodb-gls-t-1-rs0"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-2-rs0"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-2-rs1"),
                workload("znwl-mes-middleware", "mongodb-test1-rs0"),
                workload("sisyphus-system", "mongodb-deployment"),
                workload("middleware-operator", "mongodb-operator"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-1-exporter")]
        cr = {("MongoDB", "mongodb.com", "mongodb", True):
              ("ok", [("gdc-gls-middleware-t-1", "mongodb-gls-t-1")], "")}
        types = mw.merge_inventory(cr, rows, [])
        self.assertEqual(types[-1]["count"], 3)
        self.assertEqual(sum(r["count"] for r in types), 3)

    def test_system_filter_for_every_engine(self):
        cr = {(t, "group", "examples", True):
              ("ok", [("sisyphus-system", "system"), ("logging", "infra"),
                      ("devops-middleware", "app"), ("mixed", "internal")], "") for t in mw.ENGINE}
        with patch.dict(os.environ, dict(business_namespaces="logging", exclude_instances="mixed/internal")):
            types = mw.merge_inventory(cr, [], [])
        self.assertEqual(len(types), 10)
        for row in types:
            self.assertEqual(row["count"], 2)

    def test_kubectl_projection_and_partial(self):
        data = "biz\tkafka-x-broker\tKafkaCluster\tkafka-x\treg/kafka:3\tbroker\n"
        target = dict(context="", kubeconfig="")
        with patch.object(mw, "_run_kubectl", return_value=(0, data, "")):
            row = next(mw.workload_rows(target, "statefulsets", "", 10))
        cr = {("Kafka", "group", "kc", True): ("ok", [("biz", "kafka-x")], "")}
        types = mw.merge_inventory(cr, [("statefulsets", row)], ["deployments forbidden"])
        self.assertEqual(sum(r["count"] for r in types), 1)
        self.assertTrue(all(t["partial"] for t in types))

    def test_keys_and_legacy(self):
        with patch.object(os.path, "isfile", return_value=True), patch.object(mw, "_run", return_value=(0,"","")) as run:
            target = mw._validate_host(dict(host="master", user="a", port=22, key_path="/keys/a"))
            target["jump"] = mw._validate_host(dict(host="jump", user="b", port=23, key_path="/keys/b"))
            mw._ssh_run(target, ["kubectl", "version"], 5)
            cmd = run.call_args[0][0]
            self.assertIn("/keys/a", cmd)
            self.assertTrue(any("-i /keys/b" in x and "b@jump" in x for x in cmd))
        self.assertEqual(len(mw._parse_ssh_hosts("a@one:2222;two\nthree", "root", 22)), 3)
        with self.assertRaises(ValueError):
            mw._parse_ssh_hosts("-bad@host", "root", 22)


if __name__ == "__main__":
    unittest.main()
