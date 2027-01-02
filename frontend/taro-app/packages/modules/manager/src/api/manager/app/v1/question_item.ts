import type { QuestionItemService } from '../../../../rpc/manager/app/v1/question_item'
import { service } from '../../../request'

/** 练习选题移动端接口。 */
export const defQuestionItemService = service<QuestionItemService>()({
  ListPracticeChoices: 'GET /v1/app/question/choices',
})
