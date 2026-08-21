## 1. MySQL 8.0 (ARM64)  
`ash  
# 1. 解压到 /usr/local  
cd /opt/tools  
tar -xvf mysql-8.0.46-linux-glibc2.28-aarch64.tar -C /usr/local/  
ln -s /usr/local/mysql-8.0.46-linux-glibc2.28-aarch64 /usr/local/mysql  
  
# 2. 创建用户和目录  
useradd -r -s /sbin/nologin mysql  
mkdir -p /data/mysql /var/log/mysql  
chown -R mysql:mysql /data/mysql /var/log/mysql  
  
# 3. 初始化（ARM64首次较慢，约2-3分钟）  
/usr/local/mysql/bin/mysqld --initialize-insecure --user=mysql --basedir=/usr/local/mysql --datadir=/data/mysql  
` 
