import type { ReportMasteryService } from '../../../../rpc/manager/admin/v1/report_mastery'
import { service } from '../../../request'

/** 学生学情移动端接口。 */
export const defReportMasteryService = service<ReportMasteryService>()({
  GetLearnerReport: 'GET /v1/admin/report/roster/{id}',
})
