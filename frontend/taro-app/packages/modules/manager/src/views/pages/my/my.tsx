import { useReducer, useState } from 'react'
import { Button, Image, Text, View } from '@tarojs/components'
import { useDidHide, useDidShow, useRouter, useUnload } from '@tarojs/taro'
import { KratosEmpty, KratosNavBar, useThemeStore } from '@liujitcn/kratos-taro-app-core'
import KratosMyPage from '@liujitcn/kratos-taro-app-system/components/KratosMyPage'
import { icon, Page, type Block, type Query } from '../../parent'
import { createDevice } from '../../../device'
import '../../parent/education.scss'

/** MePage 展示家长个人中心并处理本页操作。 */
export default function MePage() {
  const [, redraw] = useReducer((n) => n + 1, 0)
  const route = useRouter()
  const [page] = useState(
    () => new Page(createDevice(), 'me', { ...route.params } as Query, redraw),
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

  /** 展示本页各项内容和操作。 */
  function block(item: Block, index: number) {
    const style = 'edu-' + item.kind + ' ' + (item.tone || '')
    const key = item.kind + '-' + (item.field || index)
    if (item.kind === 'empty') return <KratosEmpty key={key} title={item.text} />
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
            return (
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
          {item.hint ? <Text className='edu-hint'>{item.hint}</Text> : null}
        </View>
        {item.badge && <Text className='edu-badge'>{item.badge}</Text>}
      </View>
    )
  }

  const theme = dark ? 'theme-dark' : 'theme-light'
  const body = (
    <View className='edu-body edu-root'>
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
  )
  if (page.adult && page.visible)
    return (
      <View className={'edu-profile ' + theme}>
        <KratosMyPage>{body}</KratosMyPage>
      </View>
    )
  return (
    <View className={'edu-page ' + theme}>
      <KratosNavBar title={page.title} variant='tab' />
      {body}
    </View>
  )
}
