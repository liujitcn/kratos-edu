import { http } from '@liujitcn/kratos-uni-app-core/utils/http'
import type { HttpService } from '../views/teacher/contracts'

/** 教育接口采用的 HTTP 操作。 */
type Operation = `${'GET' | 'POST' | 'PUT' | 'DELETE'} /v1/${string}`

/** 将端内使用的 RPC 绑定到底座请求层，路径参数与查询条件分离。 */
export function service<S>() {
  return <K extends keyof S>(routes: Record<K, Operation>): HttpService<Pick<S, K>> =>
    Object.fromEntries(
      Object.entries<Operation>(routes).map(([name, route]) => {
        const [method, path] = route.split(' ')
        return [
          name,
          async (request: Record<string, unknown>) => {
            const data = Object.fromEntries(
              Object.entries(request).filter(([, value]) => value !== undefined),
            )
            let url = path.replace(/\{(\w+)\}/g, (_, key: string) => {
              const value = encodeURIComponent(String(data[key]))
              if (method === 'GET' || method === 'DELETE') delete data[key]
              return value
            })
            // 重复查询字段使用同名参数，避免各端分别转成逗号串或带方括号的键。
            if (method === 'GET') {
              const query: string[] = []
              for (const [key, value] of Object.entries(data)) {
                if (!Array.isArray(value)) continue
                for (const id of value)
                  query.push(encodeURIComponent(key) + '=' + encodeURIComponent(String(id)))
                delete data[key]
              }
              if (query.length) url += '?' + query.join('&')
            }
            const response = await http({
              url,
              method: method as 'GET' | 'POST' | 'PUT' | 'DELETE',
              authMode: 'required',
              data,
            })
            if (!path.startsWith('/v1/base/')) normalizeIds(response)
            return response
          },
        ]
      }),
    ) as HttpService<Pick<S, K>>
}

/** 兼容网关将小编号写成数值的情况，保留选项、分页和版本类型。 */
function normalizeIds(value: unknown): void {
  if (!value || typeof value !== 'object') return
  for (const [key, field] of Object.entries(value)) {
    if (/(^|_)ids?$/.test(key) && (typeof field === 'number' || Array.isArray(field))) {
      Object.assign(value, { [key]: Array.isArray(field) ? field.map(String) : String(field) })
    } else if (typeof field === 'object') normalizeIds(field)
  }
}
