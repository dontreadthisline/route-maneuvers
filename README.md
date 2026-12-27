# route-maneuvers

[《路线转向指引》系统设计讲义](https://dontreadthisline.github.io/route-maneuvers/) · [讲义源码](docs-book/)

将按行进方向排列的 GeoJSON 路线转换成简体中文转向指令。服务只读请求体，不加载路网，不调用规划引擎。Go 1.22 以上，标准库实现。

```sh
go build .
go test ./...
go vet ./...
./route-maneuvers -listen 127.0.0.1:8402
```

## 接口

`GET /api/maneuvers/health` 返回服务名和状态。`POST /api/maneuvers` 接收一份最大 8 MiB 的 FeatureCollection，兼容 go-osr 和 py-osr。每个 Feature 包含 WGS84 LineString，properties.distance 为米数，osm_way_id 和 name 可选。相邻折线必须首尾相接，允许三米的坐标偏差。

```sh
curl -fsS http://127.0.0.1:8401/api/route -H 'Content-Type: application/json' \
  -d '{"start":{"lng":116.412684,"lat":40.066612},"destination":{"lng":116.424167,"lat":40.070428},"profile":"car","uturn":false,"max":86400}' \
  | curl -fsS http://127.0.0.1:8402/api/maneuvers -H 'Content-Type: application/json' --data-binary @-
```

响应包含 `locale`、`algorithm` 和 `maneuvers`。以下是北京十八里店的第二步。

```json
{"action":"roundabout","instruction":"进入环岛，从第3个出口驶出","road":"十八里店环岛","distance":118,"at":[116.49037170410156,39.83573913574219],"first":2,"last":5,"reason":"ring-entry","exit":3}
```

`at` 是动作发生的位置，`distance` 是执行后到下一动作的米数。`first` 和 `last` 是原始 features 从零开始的闭区间。到达步骤的两个下标均为 -1。`reason` 记录决定动作的规则。继续沿同一道路时可带 `stay_on`，匝道有目的地标记时可带 `destination`。

有任一路段提供 `properties.nav` 时默认使用 topology，要求全程提供拓扑。旧路线完全没有 nav 时自动选 baseline。可在 URL 后加 `?algorithm=baseline` 强制几何算法，或加 `?algorithm=topology` 拒绝缺少拓扑的输入。400 表示请求或算法名错误，413 表示超出大小限制，422 表示路线无效，503 表示两个并发名额已满。

## 请求处理

[入口](main.go)读取[监听配置](config/app.go)，由 [bootstrap](bootstrap/app.go) 启动服务并在退出时等待在途请求结束。[路由表](routes/web.go)把两个端点交给同一个 [HTTP 控制器](app/http/controllers/maneuvers.go)。指引请求从读取正文到写完响应占用一个名额。健康检查不占用名额。

[应用服务](app/services/maneuvers.go)按整条路线选择算法。[几何基线](internal/baseline/baseline.go)和[拓扑算法](internal/topology/topology.go)共用[路线与步骤类型](internal/route/route.go)。算法先确定动作及覆盖的原始段，再由应用服务逐步生成中文。修改提示用词时可以单独测试叙述层，检查分岔规则时可以直接断言动作和原因。

## 路口选择与动作归并

在沪芦高速北端，入向为 358.52°，路线选中的匝道朝 9.38°，相差约 11°。左边另有一条朝 350.60° 的匝道。要说清这里怎么走，得先回答主路有没有延续、两条路中选哪一支。两支都是 motorway_link，主线到此结束，提示「靠右行驶」。京藏高速的另一个样本中左支仍是主线，右支才是出口，提示「从右侧出口驶出」。

go-osr 在出路段的起点提供其他允许通行的方向。上一段的 end_heading 与本段 heading 决定转角。每条备选路也有 heading、highway、name、ref 和环岛属性。方向均以正北为零，顺时针为正。首尾接驳段用 nav.way_id 识别匹配到的道路。

1. **环岛**。把连续环岛段合为一步。从入环后的节点开始，统计沿环行方向右侧可驶离的非环岛出边，加上实际选择的出口。入口不计，只有入向的路不计，终点在环岛内时省略序号。此处假设右侧通行。
2. **匝道和分流**。比较前方是否仍有主路、候选路是否都是连接道。分别处理驶出快速路、进入匝道、双匝道分流和汇入主路。支路在所选路径左边，提示靠右。两侧均有相近选项，提示走中间道路。
3. **普通路口**。候选分支与来路偏差在 45° 内、两支夹角在 2° 至 65° 才参与分岔比较，另按道路等级排除弱相关支路。若只有一条出路，通常合并自然弯道。多条出路时再比较同名、同编号、最直方向。剩下的转弯按取整后的绝对角度分成 0–10°、11–44°、45–135°、136–159° 和 160–180° 五档。
4. **中文指令**。[路口判断](internal/topology/decision.go)保留决策原因和原始段范围，[文字生成](internal/narrative/chinese.go)再组织路名、出口序号和路牌目的地。地图按范围高亮，不在浏览器里复算方向。

### 与 Valhalla 的关系

阅读的版本固定在 f3c53616。以下链接对应实现时核对的源码。

| 上游入口 | 本项目取舍 |
| --- | --- |
| [Build / Produce / Combine](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/maneuversbuilder.cc#L91) | 用一次正向遍历累加连续路段，只在入环时向前看。 |
| [IsFork](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/maneuversbuilder.cc#L2563) 和 [左右出边统计](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/enhancedtrippath.cc#L1390) | 借鉴相对所选道路的分支方向。等级和角度窗口按现有路网简化。 |
| [环岛处理](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/maneuversbuilder.cc#L3263) 和 [匝道汇入](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/maneuversbuilder.cc#L2510) | 分开处理入环与离环。汇入依据连接道、等级及角度推断。 |
| [转角表](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/baldr/turn.cc#L18) 和 [NarrativeBuilder](https://github.com/valhalla/valhalla/blob/f3c53616f3c61b2a2f3101f6884f6c33839c05b8/src/odin/narrativebuilder.cc#L200) | 使用相同的普通转角分档，独立生成简体中文。 |

这是针对 go-osr 数据的 Go 实现。当前路网未解析全部禁转关系，候选出边可能多计。暂不做车道级引导、复杂路口内部连接道折叠和实时语音播报。[真实道路回放与耗时](benchmark/README.md)比较下述旧算法与新版，未运行 Valhalla 引擎作第三组对照。

## 几何基线

在折线首尾各向内取第一个离端点至少 12 米的顶点，不足时取最远遍历到的有效点。经度差按平均纬度缩放，北为零度，顺时针为正。将出向与入向之差归一到正负 180 度，按绝对值 22、50、125、165 度划分直行、斜转、转弯、急转、掉头。相同 Way 的连续段合并，掉头除外。跨 Way 直行但出现新路名时另起一步。

编号 0 是匹配接入段。短于十米的接入段并入邻段里程，较长的末段提示接近终点。路名缺失时只报方向。基线忽略 nav，不识别环岛和备选岔路。

`ROUTE_FIXTURE=/path/to/route.json go test -run TestRecorded -v` 可以回放一份真实的路线输出，校验归并后的总里程。
