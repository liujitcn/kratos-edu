/** 首次加载时需要内容占位的教育页面。 */
export type SkeletonPage = 'today' | 'homework' | 'inbox'

/** 骨架区块及组内的占位数。 */
export interface SkeletonBlock {
  kind:
    | 'row'
    | 'days'
    | 'tiles'
    | 'heading'
    | 'stats'
    | 'progress'
    | 'filters'
    | 'field'
    | 'actions'
  cells?: number
}

/** 按真实内容的顺序组织骨架，数量仅代表占位，不表示实际数据。 */
export const skeletonLayouts: Record<SkeletonPage, SkeletonBlock[]> = {
  today: [
    { kind: 'row' },
    { kind: 'days', cells: 7 },
    { kind: 'tiles', cells: 4 },
    { kind: 'heading' },
    { kind: 'row' },
    { kind: 'row' },
    { kind: 'row' },
  ],
  homework: [
    { kind: 'row' },
    { kind: 'filters', cells: 3 },
    { kind: 'field' },
    { kind: 'actions', cells: 2 },
    { kind: 'filters', cells: 4 },
    { kind: 'heading' },
    { kind: 'row' },
    { kind: 'row' },
    { kind: 'row' },
  ],
  inbox: [
    { kind: 'filters', cells: 3 },
    { kind: 'filters', cells: 2 },
    { kind: 'actions', cells: 2 },
    { kind: 'row' },
    { kind: 'row' },
    { kind: 'row' },
    { kind: 'row' },
  ],
}
