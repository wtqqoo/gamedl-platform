import { useState } from 'react'
import { Button, Flex, Input, List, Modal, Tag, Typography } from 'antd'
import { PlusOutlined } from '@ant-design/icons'

// 快捷回复：订单消息输入框上方的常用语，点一下填进输入框。每个人在自己的浏览器里维护，存在 localStorage。

const KEY = 'console.quickReplies'
const MAX = 20
const MAX_LEN = 200
export const DEFAULT_REPLIES = [
  '您好，订单已收到，马上为您安排',
  '已经开始了，有进度会第一时间告诉您',
  '请问现在方便登录账号吗？',
  '已经完成了，麻烦确认一下，满意的话记得给个好评',
]

function loadReplies(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || 'null')
    if (Array.isArray(v)) return v.filter((x): x is string => typeof x === 'string')
  } catch {
    // 坏数据当作没有
  }
  return DEFAULT_REPLIES
}

export default function QuickReplies({ onPick }: { onPick: (text: string) => void }) {
  const [replies, setReplies] = useState(loadReplies)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState('')

  const save = (list: string[]) => {
    setReplies(list)
    localStorage.setItem(KEY, JSON.stringify(list))
  }
  const add = () => {
    const t = draft.trim()
    if (!t || replies.includes(t)) return setDraft('')
    save([...replies, t].slice(0, MAX))
    setDraft('')
  }

  return (
    <Flex wrap gap={6} align="center" className="quick-replies">
      {replies.map((r) => (
        <Tag key={r} style={{ cursor: 'pointer', marginInlineEnd: 0, maxWidth: 260, overflow: 'hidden', textOverflow: 'ellipsis' }} title={r} onClick={() => onPick(r)}>
          {r}
        </Tag>
      ))}
      <Button type="link" size="small" onClick={() => setEditing(true)} style={{ paddingInline: 4 }}>
        {replies.length ? '管理快捷回复' : '添加快捷回复'}
      </Button>
      <Modal title="快捷回复" open={editing} onCancel={() => setEditing(false)} footer={null} destroyOnHidden>
        <Typography.Paragraph type="secondary">点一下就能填进输入框。只存在这台电脑的浏览器里，最多 {MAX} 条。</Typography.Paragraph>
        <List
          size="small"
          bordered
          dataSource={replies}
          locale={{ emptyText: '还没有快捷回复' }}
          renderItem={(r) => (
            <List.Item
              actions={[
                <Button key="del" type="link" size="small" danger onClick={() => save(replies.filter((x) => x !== r))}>
                  删除
                </Button>,
              ]}
            >
              <span style={{ wordBreak: 'break-all' }}>{r}</span>
            </List.Item>
          )}
        />
        <Flex gap={8} style={{ marginTop: 12 }}>
          <Input
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onPressEnter={add}
            maxLength={MAX_LEN}
            placeholder="新的常用语，回车添加"
            disabled={replies.length >= MAX}
          />
          <Button icon={<PlusOutlined />} onClick={add} disabled={replies.length >= MAX || !draft.trim()}>
            添加
          </Button>
        </Flex>
        <Flex justify="end" style={{ marginTop: 12 }}>
          <Button type="link" size="small" onClick={() => save(DEFAULT_REPLIES)}>
            恢复默认
          </Button>
        </Flex>
      </Modal>
    </Flex>
  )
}
