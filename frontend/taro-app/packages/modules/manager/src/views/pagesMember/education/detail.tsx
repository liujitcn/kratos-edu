import { useReducer, useState } from 'react'
import { Button, Image, Input, Picker, Text, Textarea, View } from '@tarojs/components'
import Taro, { useDidHide, useDidShow, useRouter, useUnload } from '@tarojs/taro'
import {
  KratosEmpty,
  KratosNavBar,
  KratosSubmitButton,
  useThemeStore,
} from '@liujitcn/kratos-taro-app-core'
import { icon, Page, type Block, type Query } from '../../parent'
import { createDevice } from '../../../device'
import '../../parent/education.scss'

/** DetailPage 展示学习与家庭详情并处理本页操作。 */
export default function DetailPage() {
  const [, redraw] = useReducer((n) => n + 1, 0)
  const route = useRouter()
  const [page] = useState(
    () => new Page(createDevice(), 'detail', { ...route.params } as Query, redraw),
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
              className='edu-input multi'
              value={value}
              maxlength={4096}
              onInput={(e) => update(item, e.detail.value)}
            />
          ) : (
            <Input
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
                {(item.tone === 'days' || item.tone === 'stats') && (
                  <Text className='edu-bold'>{button.value}</Text>
                )}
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
    if (item.kind === 'image')
      return (
        <Image
          key={key}
          className={style}
          src={dark && item.darkSrc ? item.darkSrc : item.text}
          aria-label={item.alt}
          mode='aspectFit'
          onClick={() => void page.run(item.run)}
        />
      )
    if (item.kind === 'metrics')
      return (
        <View key={key} className='edu-metrics'>
          {item.reportMetrics?.map((metric) => (
            <View key={metric.label} className='edu-metric'>
              <View className='edu-metric-chart'>
                {metric.chart && (
                  <Image
                    className='edu-metric-ring'
                    src={metric.chart}
                    mode='scaleToFill'
                    aria-hidden='true'
                  />
                )}
                <Text className='edu-metric-value'>{metric.value}</Text>
              </View>
              <Text className='edu-metric-label'>{metric.label}</Text>
              <Text className='edu-metric-count'>{metric.count}</Text>
              <Text className='edu-metric-basis'>{metric.basis}</Text>
            </View>
          ))}
        </View>
      )
    return (
      <View key={key} className={style} onClick={() => void page.run(item.run)}>
        {item.icon && <Image className='edu-icon' src={icon(item.icon, dark)} />}
        <View className='edu-copy'>
          <Text className='edu-text'>{item.text}</Text>
          {item.detail && <Text className='edu-hint'>{item.detail}</Text>}
          {item.kind === 'meter' ? (
            <View className='edu-track'>
              <View className='edu-fill' style={{ width: item.hint + '%' }} />
            </View>
          ) : item.kind !== 'timer' && item.hint ? (
            <Text className='edu-hint'>{item.hint}</Text>
          ) : null}
        </View>
        {item.badge && <Text className='edu-badge'>{item.badge}</Text>}
        {item.action && (
          <Button
            className='edu-button edu-inline'
            disabled={page.busy}
            onClick={(event) => {
              event.stopPropagation()
              void page.run(item.action?.run)
            }}
          >
            {item.action.icon && <Image className='edu-icon' src={icon(item.action.icon, dark)} />}
            <Text>{item.action.label}</Text>
          </Button>
        )}
      </View>
    )
  }

  const skeleton = page.skeletonBlocks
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
        {skeleton ? (
          <View className='edu-skeleton' role='status' aria-label={page.t('loading')}>
            {skeleton.map((item, index) => (
              <View key={index} className={'edu-skeleton-' + item.kind} aria-hidden='true'>
                {item.kind === 'row' || item.kind === 'progress' ? (
                  <>
                    {item.kind === 'row' && (
                      <View className='edu-skeleton-shape edu-skeleton-icon' />
                    )}
                    <View className='edu-copy'>
                      <View className='edu-skeleton-shape edu-skeleton-title' />
                      <View className='edu-skeleton-shape edu-skeleton-caption' />
                      {item.kind === 'progress' && (
                        <View className='edu-skeleton-shape edu-skeleton-track' />
                      )}
                    </View>
                    <View className='edu-skeleton-shape edu-skeleton-end' />
                  </>
                ) : item.cells ? (
                  Array.from({ length: item.cells }, (_, cell) => (
                    <View key={cell} className='edu-skeleton-cell'>
                      <View className='edu-skeleton-shape' />
                      {item.kind !== 'filters' && item.kind !== 'actions' && (
                        <View className='edu-skeleton-shape' />
                      )}
                    </View>
                  ))
                ) : (
                  <>
                    <View className='edu-skeleton-shape edu-skeleton-title' />
                    {item.kind === 'field' && (
                      <View className='edu-skeleton-shape edu-skeleton-caption' />
                    )}
                  </>
                )}
              </View>
            ))}
          </View>
        ) : (
          <>
            {page.busy && !page.blocks.length && (
              <Text className='edu-note'>{page.t('loading')}</Text>
            )}
            {page.failed && (
              <KratosEmpty title={page.error}>
                <Button className='edu-button primary' onClick={() => void page.show()}>
                  {page.t('retry')}
                </Button>
              </KratosEmpty>
            )}
            {page.blocks.map(block)}
          </>
        )}
      </View>
    </View>
  )
}
