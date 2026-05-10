1. go build -o /usr/local/bin/get-api-errors get-api-errors.go

2. UserParameter (у /etc/zabbix/zabbix_agent2.conf або zabbix_agentd.conf)

UserParameter=api.errors[*],/usr/local/bin/get-api-errors -ors=$1 -output=/etc/zabbix/scripts/api-errors.txt