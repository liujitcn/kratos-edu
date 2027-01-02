import { defNotificationService } from './base/v1/notification'
import { defAnswerAttemptService as defAppAnswerAttemptService } from './manager/app/v1/answer_attempt'
import { defAnswerItemService } from './manager/app/v1/answer_item'
import { defExamCandidateService as defAppExamCandidateService } from './manager/app/v1/exam_candidate'
import { defHomeworkRecipientService as defAppHomeworkRecipientService } from './manager/app/v1/homework_recipient'
import { defAnswerAttachmentService } from './manager/app/v1/answer_attachment'
import { defClassroomInviteService as defAppClassroomInviteService } from './manager/app/v1/classroom_invite'
import { defClassroomApplicationService as defAppClassroomApplicationService } from './manager/app/v1/classroom_application'
import { defClassroomStudentLinkService } from './manager/app/v1/classroom_student_link'
import { defClassroomGuardianService as defAppClassroomGuardianService } from './manager/app/v1/classroom_guardian'
import { defFamilyGroupService } from './manager/app/v1/family_group'
import { defFamilyGuardianService } from './manager/app/v1/family_guardian'
import { defFamilyMemberService } from './manager/app/v1/family_member'
import { defFamilyInviteService } from './manager/app/v1/family_invite'
import { defFamilyApplicationService } from './manager/app/v1/family_application'
import { defReportMasteryService as defAppReportMasteryService } from './manager/app/v1/report_mastery'
import { defReportWeeklyService } from './manager/app/v1/report_weekly'
import { defPracticePlanService } from './manager/app/v1/practice_plan'
import { defPracticeSessionService } from './manager/app/v1/practice_session'
import { defQuestionItemService } from './manager/app/v1/question_item'
import { defReviewMistakeService } from './manager/app/v1/review_mistake'
import { defReviewPlanService } from './manager/app/v1/review_plan'
import { defStudentProfileService } from './manager/app/v1/student_profile'
import { defStudentPreferenceService } from './manager/app/v1/student_preference'
import { defSubjectInfoService } from './manager/app/v1/subject_info'
import { defStudentModeSessionService } from './manager/app/v1/student_mode_session'

/** 装配家长端实际使用的接口。 */
export const api = {
  ...defNotificationService,
  ...defAppAnswerAttemptService,
  ...defAnswerItemService,
  ...defAppExamCandidateService,
  ...defAppHomeworkRecipientService,
  ...defAnswerAttachmentService,
  ...defAppClassroomInviteService,
  ...defAppClassroomApplicationService,
  ...defClassroomStudentLinkService,
  ...defAppClassroomGuardianService,
  ...defFamilyGroupService,
  ...defFamilyGuardianService,
  ...defFamilyMemberService,
  ...defFamilyInviteService,
  ...defFamilyApplicationService,
  ...defAppReportMasteryService,
  ...defReportWeeklyService,
  ...defPracticePlanService,
  ...defPracticeSessionService,
  ...defQuestionItemService,
  ...defReviewMistakeService,
  ...defReviewPlanService,
  ...defStudentProfileService,
  ...defStudentPreferenceService,
  ...defSubjectInfoService,
  ...defStudentModeSessionService,
}

/** 将本端生成的服务类型提供给页面。 */
type MobileServices = typeof api
declare module '../views/parent/contracts' {
  interface Services extends MobileServices {}
}
