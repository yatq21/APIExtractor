# APIExtractor 输出结果说明

这份文档用于解释 `APIExtractor` 的终端输出和 JSON 输出分别表示什么，方便开发联调、结果复核和技术分享。

## 0. v0.1.2 边界说明

当前 v0.1.2 是端到端 MVP 闭环，不是完整前端反编译器，也不是自动漏洞扫描器。请求验证阶段真实请求固定为 GET；`POST` / `PUT` / `DELETE` / `PATCH` 等只作为 `method_guess`、method hint 或 risk hint 展示，不主动构造真实非 GET 请求。前端框架能力仅为 Next/Nuxt/Vite/Webpack/Angular/Vue/React 的轻量特征识别和标签化输出，不做完整框架路由还原。SourceMap 只做有限 `sourcesContent` 提取，sources-only 元数据不会被当作 API。风险标签表示 possible / 人工复核线索，不是漏洞成立结论。字典增强只走本地导入、离线维护和可审计版本化路线，不默认联网拉 GitHub 字典。动态浏览器采集、HAR/Burp 深度导入、登录态自动对比、框架级路由还原、完整 AST、真实非 GET 验证和远程字典自动更新不进入 v0.1.2。

## 1. 整体结构

当使用：

```bash
go run . -u http://127.0.0.1:18080 -format json -o output/result.json
```

导出的 JSON 顶层主要包含以下字段：

- `meta`：扫描任务元信息
- `output_guide`：内置字段说明，帮助直接理解导出结果
- `target`：目标和运行配置摘要
- `target_url`：入口 URL
- `target_origin`：入口域
- `wordlists`：本次使用的字典元数据
- `js_files`：抓取到的前端源码文件
- `resources`：识别出的有效资源
- `api_candidates`：归一化后的候选接口
- `api_results`：真实请求验证后的接口结果
- `summary`：统计汇总
- `errors`：流程级错误
- `budget_hits`：预算命中记录

## 2. 重点字段怎么理解

### `resources`

表示扫描过程中发现的“资源”，不一定都是接口，也可能是后续提取 API 的入口。

常见类型包括：

- `html`：页面入口
- `javascript`：前端 JS 文件
- `sourcemap`：SourceMap 文件
- `json`：JSON 资源
- `robots`：`robots.txt`
- `sitemap`：`sitemap.xml`
- `manifest`：PWA 或站点清单

重点字段：

- `url`：资源完整地址
- `path`：资源路径
- `resource_type`：资源类型
- `category`：资源分类
- `discover_source`：资源发现来源
- `should_analyze`：是否会继续参与后续提取
- `body_preview`：正文预览，便于人工确认

### `api_candidates`

表示“像接口”的候选项，来源可能是 HTML、JS、OpenAPI、robots、sitemap、响应体回流等。

重点字段：

- `raw_value`：原始提取值
- `normalized_url`：归一化后的完整 URL
- `method_guess`：方法猜测，例如 `GET`、`POST`；非 GET 只表示前端线索，不代表工具会真实发起非 GET 请求
- `category`：接口语义分类
- `discover_rule`：命中的提取规则
- `confidence`：提取可信度
- `path`：路径部分
- `sample_query`：示例查询参数

### `api_results`

这是最核心的输出，表示工具已经用 GET 受控验证过这些候选接口。

重点字段：

- `api_url`：接口地址
- `method`：真实请求方法；当前 v0.1.2 固定为 `GET`
- `status_code`：HTTP 状态码
- `content_length`：响应长度
- `response_time`：响应耗时，单位毫秒
- `content_type`：响应类型
- `response_sample`：响应预览
- `risk_tags`：风险标签，表示 possible / 人工复核线索，不是漏洞成立结论
- `sensitive_matches`：敏感信息命中
- `risk_evidence`：触发风险标签的最小证据
- `risk_score`：风险分数
- `risk_level`：风险等级
- `curl_command`：可复现请求的 curl 命令

## 3. 风险分数和风险等级

工具会根据状态码、接口语义、是否有敏感数据、是否命中调试信息等信号计算风险分数。

分级规则：

- `critical`：`risk_score >= 55`
- `high`：`risk_score >= 35`
- `medium`：`risk_score >= 18`
- `low`：`risk_score > 0`
- `info`：其余情况

一般理解方式：

- `critical`：高危，优先处理
- `high`：高风险，需要重点复核
- `medium`：中风险，存在明显暴露面或可疑线索
- `low`：低风险，更多是辅助线索
- `info`：信息项，用于保留验证结果

## 4. 常见风险标签说明

常见 `risk_tags` 含义如下：

- `sensitive_data_possible`：响应中疑似包含敏感信息
- `unauth_access_possible`：请求成功且返回了有意义内容，疑似未授权访问
- `internal_api_exposed`：内部语义接口对外可达
- `admin_api_exposed`：管理/后台语义接口对外可达
- `authenticated_api_exposed`：需要鉴权语义的接口成功响应
- `swagger_exposed`：API 文档暴露
- `graphql_endpoint_exposed`：GraphQL 入口暴露
- `debug_info_exposed`：响应中有异常、堆栈、调试信息
- `source_map_exposed`：SourceMap 暴露
- `auth_required`：接口表现出鉴权要求
- `forbidden`：接口返回 403
- `redirect_to_login`：接口跳转到登录页
- `large_json_response`：返回体较大，可能包含较多业务数据
- `low_confidence`：该候选由启发式归一化得到，可信度较低

## 5. 终端输出怎么看

终端输出现在会按风险从高到低分组，例如：

```text
---- CRITICAL RISK (2) ----
[1] [CRITICAL|80] http://127.0.0.1:18080/api/v1/users
    method=GET status=200 time=21ms size=512 type=application/json
    category=public-api confidence=high source=javascript
    tags=sensitive_data_possible,unauth_access_possible
    evidence=sensitive_data_possible:successful response contains sensitive indicators
```

可按下面的顺序理解：

1. 先看分组：确认优先级
2. 再看 URL、方法、状态码：判断接口是否真的可达
3. 看 `category`：判断是公开接口、鉴权接口、内部接口还是文档入口
4. 看 `tags` 和 `evidence`：判断为什么被判成这个风险
5. 看 `curl`：需要复现时可直接拿去验证；当前生成的 curl 也固定使用 GET

## 6. 实际作用

这份输出的实际价值主要有三点：

- 帮助从页面、JS、文档、字典路径中补足 API 入口
- 帮助对候选接口做 GET 受控验证，而不是只停留在字符串提取
- 帮助按风险高低组织结果，优先复核最值得关注的接口

## 7. 推荐汇报方式

如果你后面要做分享，可以按下面这句话概括：

“这个模块不是简单提取 URL，而是把资源发现、候选归一化、接口验证、风险打标和结果排序串成了一条完整链路，最终输出的是可验证、可复现、可排序的 API 风险结果。”
