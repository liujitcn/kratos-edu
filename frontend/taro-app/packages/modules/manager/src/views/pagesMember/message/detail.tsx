import { useReducer, useState } from 'react'
import { Button, Image, Text, View } from '@tarojs/components'
import Taro, { useDidHide, useDidShow, useRouter, useUnload } from '@tarojs/taro'
import { KratosEmpty, KratosNavBar, useThemeStore } from '@liujitcn/kratos-taro-app-core'
import { icon, Page, type Block, type Query } from '../../parent'
import { createDevice } from '../../../device'
import '../../parent/education.scss'

/** MessagePage 展示家长消息详情并处理本页操作。 */
export default function MessagePage() {
  const [, redraw] = useReducer((n) => n + 1, 0)
  const route = useRouter()
  const [page] = useState(
    () => new Page(createDevice(), 'message', { ...route.params } as Query, redraw),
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
  return (
    <View className={'edu-page ' + theme}>
      <KratosNavBar
        title={page.title}
        variant='page'
        onBack={() => {
          void Taro.navigateBack({ delta: 1 }).catch(() => page.home())
        }}
      />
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
