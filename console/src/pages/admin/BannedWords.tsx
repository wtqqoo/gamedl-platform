import { useCallback, useEffect, useMemo, useState } from 'react'
import { App, Button, Card, Empty, Flex, Input, Popconfirm, Spin, Tag, Typography } from 'antd'
import { adminApi, type BannedWord } from '../../api'
import { errMsg } from '../../format'

// 违禁词：商品标题和介绍、店铺名称和介绍、打手自我介绍、入驻申请里出现就拦下，并告诉对方是哪个词。
// 比对时忽略大小写、全角半角、空格和常见分隔符，“外 挂”“外-挂”都算“外挂”。已经发布的内容不受影响，要处理请到“商品巡查”。
export default function BannedWords() {
  const { message } = App.useApp()
  const [words, setWords] = useState<BannedWord[]>([])
  const [loading, setLoading] = useState(true)
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [filter, setFilter] = useState('')

  const load = useCallback(async () => {
    try {
      setWords(await adminApi.bannedWords())
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setLoading(false)
    }
  }, [message])
  useEffect(() => {
    load()
  }, [load])

  const add = async () => {
    const list = input.split(/[\n,，、;；]+/).map((w) => w.trim()).filter(Boolean)
    if (!list.length) return message.warning('请填写要加的词')
    setBusy(true)
    try {
      const { added } = await adminApi.addBannedWords(list)
      message.success(added ? `加了 ${added} 个词` : '这些词都已经在表里了')
      setInput('')
      load()
    } catch (e) {
      message.error(errMsg(e))
    } finally {
      setBusy(false)
    }
  }

  const remove = async (w: BannedWord) => {
    try {
      await adminApi.deleteBannedWord(w.word)
      setWords((cur) => cur.filter((x) => x.id !== w.id))
    } catch (e) {
      message.error(errMsg(e))
    }
  }

  const shown = useMemo(() => (filter ? words.filter((w) => w.word.includes(filter.toLowerCase())) : words), [words, filter])

  return (
    <Flex vertical gap={16}>
      <Card title="添加违禁词">
        <Typography.Paragraph type="secondary">
          商品标题和介绍、店铺名称和介绍、打手自我介绍、入驻申请里出现这些词就不能提交，会提示是哪个词。比对时不分大小写和全角半角，也忽略空格和短横线这类分隔符。已经发布的内容不受影响，要处理请到“商品巡查”下架。
        </Typography.Paragraph>
        <Input.TextArea rows={3} value={input} onChange={(e) => setInput(e.target.value)} placeholder="一行一个，或用逗号、顿号分开，例如：外挂、脚本、代充" maxLength={4000} />
        <Flex justify="end" style={{ marginTop: 12 }}>
          <Button type="primary" onClick={add} loading={busy}>
            添加
          </Button>
        </Flex>
      </Card>
      <Card title={`词表（${words.length}）`} extra={<Input.Search placeholder="查找" allowClear style={{ width: 180 }} onChange={(e) => setFilter(e.target.value.trim())} />}>
        {loading ? (
          <Spin />
        ) : shown.length ? (
          <Flex wrap gap={8} className="banned-words">
            {shown.map((w) => (
              <Popconfirm key={w.id} title={`删除“${w.word}”？`} okText="删除" onConfirm={() => remove(w)}>
                <Tag closable onClose={(e) => e.preventDefault()} style={{ fontSize: 14, padding: '2px 8px', cursor: 'pointer' }}>
                  {w.word}
                </Tag>
              </Popconfirm>
            ))}
          </Flex>
        ) : (
          <Empty description={filter ? '没有找到' : '还没有违禁词'} />
        )}
      </Card>
    </Flex>
  )
}
