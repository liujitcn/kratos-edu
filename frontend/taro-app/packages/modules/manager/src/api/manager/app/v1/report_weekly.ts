import type { ReportWeeklyService } from '../../../../rpc/manager/app/v1/report_weekly'
import { service } from '../../../request'

/** 家庭周报移动端接口。 */
export const defReportWeeklyService = service<ReportWeeklyService>()({
  GetWeeklyReport: 'GET /v1/app/report/weekly',
})
