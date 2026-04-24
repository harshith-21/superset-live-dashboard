{
  "tableName": "__PINOT_TABLE_NAME__",
  "tableType": "REALTIME",
  "segmentsConfig": {
    "schemaName": "__PINOT_SCHEMA_NAME__",
    "timeColumnName": "ts",
    "retentionTimeUnit": "DAYS",
    "retentionTimeValue": "7",
    "replicasPerPartition": "1"
  },
  "tenants": {
    "broker": "DefaultTenant",
    "server": "DefaultTenant"
  },
  "tableIndexConfig": {
    "loadMode": "MMAP",
    "streamConfigs": {
      "streamType": "kafka",
      "stream.kafka.topic.name": "__KAFKA_TOPIC__",
      "stream.kafka.broker.list": "__KAFKA_BROKERS__",
      "stream.kafka.decoder.class.name": "org.apache.pinot.plugin.inputformat.json.JSONMessageDecoder",
      "stream.kafka.consumer.type": "LowLevel",
      "stream.kafka.consumer.prop.auto.offset.reset": "largest",
      "security.protocol": "__KAFKA_SECURITY_PROTOCOL__",
      "sasl.mechanism": "__KAFKA_SASL_MECHANISM__",
      "sasl.kerberos.service.name": "__KAFKA_SASL_KERBEROS_SERVICE_NAME__",
      "realtime.segment.flush.threshold.rows": "500000",
      "realtime.segment.flush.threshold.time": "5m"
    }
  }
}
