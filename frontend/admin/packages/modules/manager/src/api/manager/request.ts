/** 把 ts-proto 的 oneof 联合类型转换成 HTTP 网关接收的扁平字段。 */
export function encodeRequest<T>(request: T): T {
  return JSON.parse(
    JSON.stringify(request, (_key, value) => {
      if (value === null || typeof value !== "object" || Array.isArray(value)) return value;
      for (const [key, item] of Object.entries(value)) {
        if (item && typeof item === "object" && "$case" in item && typeof item.$case === "string") {
          return { ...value, [key]: undefined, [item.$case]: Reflect.get(item, item.$case) };
        }
      }
      return value;
    })
  );
}
