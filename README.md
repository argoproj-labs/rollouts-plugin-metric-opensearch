# rollouts-plugin-metric-opensearch

[![Go Report Card](https://goreportcard.com/badge/github.com/argoproj-labs/rollouts-plugin-metric-opensearch)](https://goreportcard.com/report/github.com/argoproj-labs/rollouts-plugin-metric-opensearch)
[![GitHub license](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/argoproj-labs/rollouts-plugin-metric-opensearch/blob/master/LICENSE)

The `rollouts-plugin-metric-opensearch` is an OpenSearch plugin designed for use with the Argo Rollouts plugin system. This plugin enables the integration of OpenSearch metrics into Argo Rollouts, allowing for advanced metric analysis and monitoring during application rollouts.

> [!IMPORTANT]
> The OpenSearch Metric Plugin relies on aggregation query results to function correctly. Aggregation queries in OpenSearch allow for the computation of metrics, such as averages, sums, and counts, over a set of documents. This plugin specifically requires the presence of an aggregation block in the query results to operate. If the query results do not contain an aggregation block, the plugin will be unable to process the data and will not function as intended. Therefore, it is essential to ensure that all queries used with this plugin include the necessary aggregation blocks to enable accurate metric analysis and monitoring.

## Features

- **Metric Integration:** Seamlessly integrates OpenSearch metrics with Argo Rollouts.

- **Custom Queries:** Supports custom OpenSearch queries for flexible metric retrieval.

- **Error Handling:** Robust error handling to ensure reliable metric collection.

- **Debugging Support:** Provides options for building debug versions and attaching debuggers.

## Build & Debug

To build the plugin, use the following commands:

### Release Build

```bash
make build-rollouts-plugin-metric-opensearch
```

### Debug Build

```bash
make build-rollouts-plugin-metric-opensearch-debug
```

### Attaching a debugger to debug build

If using goland you can attach a debugger to the debug build by following the directions https://www.jetbrains.com/help/go/attach-to-running-go-processes-with-debugger.html

You can also do this with many other debuggers as well. Including cli debuggers like delve.

## Using a Metric Plugin

There are two methods of installing and using an argo rollouts plugin. The first method is to mount up the plugin executable
into the rollouts controller container. The second method is to use a HTTP(S) server to host the plugin executable.

### Mounting the plugin executable into the rollouts controller container

There are a few ways to mount the plugin executable into the rollouts controller container. Some of these will depend on your
particular infrastructure. Here are a few methods:

- Using an init container to download the plugin executable
- Using a Kubernetes volume mount with a shared volume such as NFS, EBS, etc.
- Building the plugin into the rollouts controller container

Then you can use setup the configmap to point to the plugin executable. Example:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: argo-rollouts-config
data:
  metricProviderPlugins: |-
    - name: "argoproj-labs/opensearch-metric-plugin" # name of the plugin uses the name to find this configuration, it must match the name required by the plugin
      location: "file://./my-custom-plugin" # supports http(s):// urls and file://
```

### Using a HTTP(S) server to host the plugin executable

Argo Rollouts supports downloading the plugin executable from a HTTP(S) server. To use this method, you will need to
set the plugin's `location` in the `metricProviderPlugins` key of the `argo-rollouts-config` configmap to an http(s) url. Example:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: argo-rollouts-config
data:
  metricProviderPlugins: |-
    - name: "argoproj-labs/opensearch-metric-plugin" # name of the plugin uses the name to find this configuration, it must match the name required by the plugin
      location: "https://github.com/argoproj-labs/rollouts-plugin-metric-opensearch/releases/download/v0.0.1/rollouts-plugin-metric-opensearch-linux-amd64" # supports http(s):// urls and file://
      sha256: "fca8e1cca6b0a21d7021088d8672852df3f3d15b945b0ba47a67923ecfcd506c" #optional sha256 checksum of the plugin executable
```

For arm64 nodes, use `rollouts-plugin-metric-opensearch-linux-arm64` with sha256 `29bd12e29718c17363b4a5ba3d60d56ba2b496edaa88bb114cca8323a229f8e6`. If the checksum does not match, the controller exits with `does not match expected hash`.

### Sample Analysis Template

The `successCondition` checks that the error count in the last 5 minutes should be lower than or equal to the error count in the previous 5 minutes.

The plugin reads only the `doc_count` of each `logs_per_5min` bucket, so the query filters on `"Level": "Error"` and the buckets count error logs. A sub-aggregation such as a `filter` inside the buckets is ignored. The `date_range` aggregation always returns both buckets, so `result` is `[previous 5 minutes, last 5 minutes]`, and `[0,0]` when there are no errors. A `date_histogram` returns no buckets when no document matches, and then `result[len(result)-2]` fails the measurement with an error. Its buckets are also aligned to the clock, so the last one often covers only part of the window.

> [!TIP]
> Note: The fields `successCondition`, `"gte": "now-10m/m"`, the `ranges`, and `"Level": "Error"` can be configured by your check actions. For example, if you want to compare the **"Warning"** log count of the last 15 minutes with the 15 minutes before, you can adjust these fields accordingly: set `"gte": "now-30m/m"`, the ranges to `now-30m/m`-`now-15m/m` and `now-15m/m`-`now/m`, and `"Level": "Warning"`.

An example for this sample plugin below.

```
apiVersion: argoproj.io/v1alpha1
kind: AnalysisTemplate
metadata:
  name: success-rate
spec:
  args:
    - name: service-name
  metrics:
    - name: success-rate
      interval: 10s
      successCondition: result[len(result)-1] <= result[len(result)-2]
      failureLimit: 2
      count: 3
      provider:
        plugin:
          argoproj-labs/opensearch-metric-plugin:
            address: http://localhost:9200/
            username: foo
            password: bar
            insecureSkipVerify: false
            index: sample-index
            query: |
              {
                "size": 0,
                "query": {
                  "bool": {
                    "filter": [
                      { "term": { "Level": "Error" } },
                      { "range": { "@timestamp": { "gte": "now-10m/m", "lt": "now/m" } } }
                    ]
                  }
                },
                "aggs": {
                  "logs_per_5min": {
                    "date_range": {
                      "field": "@timestamp",
                      "ranges": [
                        { "from": "now-10m/m", "to": "now-5m/m" },
                        { "from": "now-5m/m", "to": "now/m" }
                      ]
                    }
                  }
                }
              }
```

### Sample Analysis Result

Opensearch query should response like below. The measurement value is `[6,3]`, so the check passes:

```
{
  "took": 22,
  "timed_out": false,
  "_shards": {
    "total": 1,
    "successful": 1,
    "skipped": 0,
    "failed": 0
  },
  "hits": {
    "total": {
      "value": 9,
      "relation": "eq"
    },
    "max_score": null,
    "hits": []
  },
  "aggregations": {
    "logs_per_5min": {
      "buckets": [
        {
          "key": "2024-10-25T14:00:00.000Z-2024-10-25T14:05:00.000Z",
          "from": 1.7298648E12,
          "from_as_string": "2024-10-25T14:00:00.000Z",
          "to": 1.7298651E12,
          "to_as_string": "2024-10-25T14:05:00.000Z",
          "doc_count": 6
        },
        {
          "key": "2024-10-25T14:05:00.000Z-2024-10-25T14:10:00.000Z",
          "from": 1.7298651E12,
          "from_as_string": "2024-10-25T14:05:00.000Z",
          "to": 1.7298654E12,
          "to_as_string": "2024-10-25T14:10:00.000Z",
          "doc_count": 3
        }
      ]
    }
  }
}
```

## Credit

The development of this plugin was inspired by the [Argo Rollouts Prometheus Metric Plugin](https://github.com/argoproj-labs/rollouts-plugin-metric-sample-prometheus). Leveraging the knowledge and design principles from the Prometheus plugin, this OpenSearch Metric Plugin was created to provide similar functionality for OpenSearch metrics. The foundational concepts and architecture were adapted to suit the specific requirements and capabilities of OpenSearch, ensuring seamless integration and reliable performance within the Argo Rollouts ecosystem.
