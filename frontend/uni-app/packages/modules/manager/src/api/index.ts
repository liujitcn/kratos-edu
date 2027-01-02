import { defNotificationService } from './base/v1/notification'
import { defClassroomInfoService } from './manager/admin/v1/classroom_info'
import { defClassroomTeacherSubjectService } from './manager/admin/v1/classroom_teacher_subject'
import { defClassroomMemberService } from './manager/admin/v1/classroom_member'
import { defClassroomStudentService } from './manager/admin/v1/classroom_student'
import { defClassroomInviteService as defAdminClassroomInviteService } from './manager/admin/v1/classroom_invite'
import { defClassroomApplicationService as defAdminClassroomApplicationService } from './manager/admin/v1/classroom_application'
import { defClassroomGuardianService as defAdminClassroomGuardianService } from './manager/admin/v1/classroom_guardian'
import { defExamSessionService } from './manager/admin/v1/exam_session'
import { defExamCandidateService as defAdminExamCandidateService } from './manager/admin/v1/exam_candidate'
import { defAnswerAttemptService as defAdminAnswerAttemptService } from './manager/admin/v1/answer_attempt'
import { defAnswerGradingService } from './manager/admin/v1/answer_grading'
import { defHomeworkTaskService } from './manager/admin/v1/homework_task'
import { defHomeworkRecipientService as defAdminHomeworkRecipientService } from './manager/admin/v1/homework_recipient'
import { defReportClassSummaryService } from './manager/admin/v1/report_class_summary'
import { defReportMasteryService as defAdminReportMasteryService } from './manager/admin/v1/report_mastery'
import { defAnswerAttemptService as defAppAnswerAttemptService } from './manager/app/v1/answer_attempt'
import { defAnswerItemService } from './manager/app/v1/answer_item'
import { defClassroomInviteService as defAppClassroomInviteService } from './manager/app/v1/classroom_invite'
import { defClassroomApplicationService as defAppClassroomApplicationService } from './manager/app/v1/classroom_application'
import { defFamilyGroupService } from './manager/app/v1/family_group'
import { defSubjectInfoService } from './manager/app/v1/subject_info'
import { defStudentModeSessionService } from './manager/app/v1/student_mode_session'

/** 装配教师端实际使用的接口。 */
export const api = {
  ...defNotificationService,
  ...defClassroomInfoService,
  ...defClassroomTeacherSubjectService,
  ...defClassroomMemberService,
  ...defClassroomStudentService,
  ...defAdminClassroomInviteService,
  ...defAdminClassroomApplicationService,
  ...defAdminClassroomGuardianService,
  ...defExamSessionService,
  ...defAdminExamCandidateService,
  ...defAdminAnswerAttemptService,
  ...defAnswerGradingService,
  ...defHomeworkTaskService,
  ...defAdminHomeworkRecipientService,
  ...defReportClassSummaryService,
  ...defAdminReportMasteryService,
  ...defAppAnswerAttemptService,
  ...defAnswerItemService,
  ...defAppClassroomInviteService,
  ...defAppClassroomApplicationService,
  ...defFamilyGroupService,
  ...defSubjectInfoService,
  ...defStudentModeSessionService,
}

/** 将本端生成的服务类型提供给页面。 */
type MobileServices = typeof api
declare module '../views/teacher/contracts' {
  interface Services extends MobileServices {}
}
