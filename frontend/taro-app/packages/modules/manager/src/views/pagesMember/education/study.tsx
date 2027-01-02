import { useReducer, useState } from 'react'
import { Button, Image, Input, Picker, Text, Textarea, View } from '@tarojs/components'
import { useDidHide, useDidShow, useRouter, useUnload } from '@tarojs/taro'
import {
  KratosEmpty,
  KratosNavBar,
  KratosSubmitButton,
  useThemeStore,
} from '@liujitcn/kratos-taro-app-core'
import { icon, Page, type Block, type Query } from '../../parent'
import { createDevice } from '../../../device'
import '../../parent/education.scss'

/** StudyPage 展示家庭设备作答并处理本页操作。 */
export default function StudyPage() {
  const [, redraw] = useReducer((n) => n + 1, 0)
  const route = useRouter()
  const [page] = useState(
    () => new Page(createDevice(), 'study', { ...route.params } as Query, redraw),
  )
  const dark = useThemeStore().theme === 'dark'
  useDidShow(() => {
    void page.show()
  })
  useDidHide(() => page.hide())
  useUnload(() => {
    page.hide()
    page.clearPrivate()
  })

  /** 更新页面本地输入，不在输入法拼写时发请求。 */
  function update(item: Block, value: string) {
    if (item.field) page.form[item.field] = value
    redraw()
  }

  /** 展示本页各项内容和操作。 */
  function block(item: Block, index: number) {
    const value = page.form[item.field || ''] || ''
    const style = 'edu-' + item.kind + ' ' + (item.tone || '')
    const key = item.kind + '-' + (item.field || index)
    if (item.kind === 'empty') return <KratosEmpty key={key} title={item.text} />
    if (item.kind === 'field') {
      const input = item.input
      return (
        <View className={style} key={key}>
          <Text className='edu-label'>{item.text}</Text>
          {input === 'time' || input === 'date' ? (
            <Picker
              mode={input}
              value={value}
              onChange={(e) => update(item, String(e.detail.value))}
            >
              <View className='edu-input'>{value || page.t('select')}</View>
            </Picker>
          ) : input === 'textarea' ? (
            <Textarea
              disabled={page.busy}
              className='edu-input multi'
              value={value}
              maxlength={4096}
              onInput={(e) => update(item, e.detail.value)}
            />
          ) : (
            <Input
              disabled={page.busy}
              maxlength={item.input === 'text' ? 4096 : 140}
              type={input === 'digit' ? 'digit' : input === 'number' ? 'number' : 'text'}
              className='edu-input'
              value={value}
              onInput={(e) => update(item, e.detail.value)}
            />
          )}
        </View>
      )
    }
    if (item.kind === 'controls')
      return (
        <View key={key} className={style}>
          {item.controls?.map((button, i) => {
            const className =
              'edu-button ' + (button.tone || '') + (button.icon ? ' with-icon' : '')
            const content = (
              <>
                {button.icon && <Image className='edu-icon' src={icon(button.icon, dark)} />}
                <Text>{button.label}</Text>
              </>
            )
            return button.submit ? (
              <KratosSubmitButton
                key={i}
                className={className}
                disabled={page.busy}
                onSubmit={() => page.run(button.run)}
              >
                {content}
              </KratosSubmitButton>
            ) : (
              <Button
                key={i}
                className={className}
                disabled={page.busy}
                onClick={() => void page.run(button.run)}
              >
                {content}
              </Button>
            )
          })}
        </View>
      )
    return (
      <View key={key} className={style} onClick={() => void page.run(item.run)}>
        {item.icon && <Image className='edu-icon' src={icon(item.icon, dark)} />}
        <View className='edu-copy'>
          <Text className='edu-text'>{item.text}</Text>
          {item.detail && <Text className='edu-hint'>{item.detail}</Text>}
          {item.kind !== 'timer' && item.hint ? (
            <Text className='edu-hint'>{item.hint}</Text>
          ) : null}
        </View>
        {item.badge && <Text className='edu-badge'>{item.badge}</Text>}
      </View>
    )
  }

  const theme = dark ? 'theme-dark' : 'theme-light'
  return (
    <View className={'edu-page ' + theme}>
      <KratosNavBar title={page.title} variant='tab' />
      <View className='edu-body'>
        {page.busy && !page.blocks.length && <Text className='edu-note'>{page.t('loading')}</Text>}
        {page.failed && (
          <KratosEmpty title={page.error}>
            <Button className='edu-button primary' onClick={() => void page.show()}>
              {page.t('retry')}
            </Button>
          </KratosEmpty>
        )}
        {page.blocks.map(block)}
      </View>
    </View>
  )
}
