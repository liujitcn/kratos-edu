import type { StudentPreferenceService } from '../../../../rpc/manager/app/v1/student_preference'
import { service } from '../../../request'

/** 学习偏好移动端接口。 */
export const defStudentPreferenceService = service<StudentPreferenceService>()({
  SetStudyPreference: 'PUT /v1/app/student/{id}/preference',
})
