import type { ReportClassSummaryService } from '../../../../rpc/manager/admin/v1/report_class_summary'
import { service } from '../../../request'

/** 班级学情移动端接口。 */
export const defReportClassSummaryService = service<ReportClassSummaryService>()({
  GetTeachingDesk: 'GET /v1/admin/report/desk',
  GetClassReport: 'GET /v1/admin/report/classrooms/{id}',
})
