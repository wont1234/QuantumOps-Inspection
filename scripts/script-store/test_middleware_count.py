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
        return code, read("middleware_summary.csv"), read("middleware_masters.csv")

    def test_duplicate_uid_and_same_context(self):
        code, summary, audit = self.execute()
        self.assertEqual(code, 0)
        self.assertEqual(summary[-1][summary[0].index("已部署")], "2")
        self.assertEqual(audit[2][3], "同集群备用")
        self.assertEqual(audit[3][1], "jump")
        self.assertTrue(any("--kubeconfig /etc/kubernetes/admin.conf" in r for h, r, _ in self.commands if h == "node1"))
        self.assertFalse(any("get kafkaclusters" in r for h, r, _ in self.commands if h == "node2"))
        for h, remote, cmd in self.commands:
            if h == "node3":
                self.assertIn("ops@jump", " ".join(cmd))
                self.assertIn("carol@node3", cmd)
            self.assertNotIn("secret", remote.lower())

    def test_partial_retry_without_duplicate(self):
        self.denied.add("node1")
        code, summary, audit = self.execute()
        self.assertEqual((code, summary[-1][summary[0].index("已部署")], audit[2][3]), (0, "2", "计入"))

    def test_unreachable(self):
        self.failed.add("node3")
        code, summary, audit = self.execute()
        self.assertEqual((code, summary[-1][summary[0].index("已部署")], audit[3][3]), (2, "1", "失败"))

    def test_permission_gap(self):
        self.denied.add("node3")
        code, summary, audit = self.execute()
        self.assertEqual((code, audit[3][3]), (2, "计入（部分）"))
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

    def test_business_mongo(self):
        def workload(ns, name, ready, image="mongo", replicas="3"):
            return ("statefulsets", (ns, name, "", "", replicas, ready, image, "", "7", "7"))
        rows = [workload("gdc-gls-middleware-t-1", "mongodb-gls-t-1-rs0", "3"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-2-rs0", "3"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-2-rs1", "3"),
                workload("znwl-mes-middleware", "mongodb-test1-rs0", "", replicas="1"),
                workload("sisyphus-system", "mongodb-deployment", "1"),
                workload("middleware-operator", "mongodb-operator", "0"),
                workload("gdc-gls-middleware-t-1", "mongodb-gls-t-1-exporter", "1")]
        cr = {("MongoDB", "mongodb.com", "mongodb", True):
              ("ok", [("gdc-gls-middleware-t-1", "mongodb-gls-t-1")], "")}
        types, history, excluded = mw.merge_inventory(cr, rows, [])
        self.assertEqual(len(history), 3)
        self.assertEqual(len(excluded), 3)
        self.assertEqual(types[-1]["states"], {"就绪": 2, "未就绪": 1, "未知": 0})
        self.assertEqual(history[-1][2:5], ["mongodb-test1", "未就绪", "0/1"])

    def test_system_filter_and_status_for_every_engine(self):
        cr = {(t, "group", "examples", True):
              ("ok", [("sisyphus-system", "system"), ("logging", "infra"),
                      ("devops-middleware", "app"), ("mixed", "internal")], "") for t in mw.ENGINE}
        with patch.dict(os.environ, dict(business_namespaces="logging", exclude_instances="mixed/internal")):
            types, history, excluded = mw.merge_inventory(cr, [], [])
        self.assertEqual(len(history), 20)
        self.assertEqual(len(excluded), 20)
        for row in types:
            self.assertEqual(row["states"]["未知"], 2)
            self.assertEqual(row["count"], sum(row["states"].values()))

    def test_kubectl_projection_and_partial(self):
        data = "biz\tkafka-x-broker\tKafkaCluster\tkafka-x\t3\t2\treg/kafka:3\tbroker\t1\t1\n"
        target = dict(context="", kubeconfig="")
        with patch.object(mw, "_run_kubectl", return_value=(0, data, "")):
            row = next(mw.workload_rows(target, "statefulsets", "", 10))
        cr = {("Kafka", "group", "kc", True): ("ok", [("biz", "kafka-x")], "")}
        types, history, _ = mw.merge_inventory(cr, [("statefulsets", row)], ["deployments forbidden"])
        self.assertEqual(history[0][2:5], ["kafka-x", "未就绪", "2/3"])
        self.assertEqual(len(history), 1)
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
