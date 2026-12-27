# route-maneuvers

将按行进方向排列的 GeoJSON 路线转换成简体中文转向指令。服务只读请求体，不加载路网，不调用规划引擎。Go 1.22 以上，标准库实现。

```sh
go test ./...
go run . -listen 127.0.0.1:8402
```

## 接口

`GET /api/maneuvers/health` 返回服务名和状态。`POST /api/maneuvers` 接收一份最大 8 MiB 的 FeatureCollection，兼容 go-osr 和 py-osr。每个 Feature 包含 WGS84 LineString，properties.distance 为米数，osm_way_id 和 name 可选。相邻折线必须首尾相接，允许三米的坐标偏差。

```sh
curl -fsS http://127.0.0.1:8401/api/route -H 'Content-Type: application/json' \
  -d '{"start":{"lng":116.412684,"lat":40.066612},"destination":{"lng":116.424167,"lat":40.070428},"profile":"car","uturn":false,"max":86400}' \
  | curl -fsS http://127.0.0.1:8402/api/maneuvers -H 'Content-Type: application/json' --data-binary @-
```

响应包含 `locale` 和 `maneuvers`。天通苑样本的第三步如下。

```json
{"action":"left","instruction":"左转进入立水桥东一路","road":"立水桥东一路","distance":344,"at":[116.41511535644531,40.0665283203125],"first":3,"last":4}
```

动作发生在 at，执行后沿本步行进 distance 米。first 和 last 是原始 features 数组从零开始的闭区间。到达步骤用两个 -1 表示无后续线段。400 代表 JSON 格式错误，413 表示超出大小限制，422 表示路线数据无效，503 表示两条并发名额已满。

## 几何规则

在折线首尾各向内取第一个离端点至少 12 米的顶点，不足时取最远遍历到的有效点。经度差按平均纬度缩放，北为零度，顺时针为正。将出向与入向之差归一到正负 180 度，按绝对值 22、50、125、165 度划分直行、斜转、转弯、急转、掉头。相同 Way 的连续段合并，掉头除外。跨 Way 直行但出现新路名时另起一步。

编号 0 是匹配接入段。短于十米的接入段并入邻段里程，较长的末段提示接近终点。路名缺失时只报方向。没有车道、环岛出口编号、实时位置和备选岔路数据，只供路线预览。

`ROUTE_FIXTURE=/path/to/route.json go test -run TestRecorded -v` 可以回放一份真实的路线输出，校验归并后的总里程。
