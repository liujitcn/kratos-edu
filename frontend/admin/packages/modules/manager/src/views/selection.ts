/** 读取下拉入口的正整数 ID，保留 int64 的字符串精度。 */
export function selectionId(value: unknown): string | undefined {
  return typeof value === "string" && /^[1-9]\d{0,18}$/.test(value) && BigInt(value) <= 9223372036854775807n ? value : undefined;
}
