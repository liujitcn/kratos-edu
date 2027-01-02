import type { ReportMasteryService } from '../../../../rpc/manager/app/v1/report_mastery'
import { service } from '../../../request'

/** 家庭学情移动端接口。 */
export const defReportMasteryService = service<ReportMasteryService>()({
  GetToday: 'GET /v1/app/report/today',
  GetChildReport: 'GET /v1/app/report/child',
})
