import { useRef, useState } from 'react'
import { App, Image, Upload } from 'antd'
import type { UploadFile } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { uploadImage } from '../api/client'
import { errMsg } from '../format'

const TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/gif']

// ImagesUpload 是表单里的多图上传（value 是图片地址数组），用于订单截图。
export function ImagesUpload({
  value,
  onChange,
  max = 6,
  purpose = 'evidence',
}: {
  value?: string[]
  onChange?: (v: string[]) => void
  max?: number
  purpose?: 'evidence' | 'shop'
}) {
  const { message } = App.useApp()
  const [busy, setBusy] = useState(0)
  const [preview, setPreview] = useState('')
  const list = value || []
  const latest = useRef(list)
  latest.current = list
  const files: UploadFile[] = list.map((url) => ({ uid: url, name: url.split('/').pop() || url, status: 'done', url }))

  const before = (file: File) => {
    if (!TYPES.includes(file.type)) {
      message.warning('只支持 jpg、png、webp、gif 图片')
      return Upload.LIST_IGNORE
    }
    return true
  }

  return (
    <>
      <Upload
        accept={TYPES.join(',')}
        listType="picture-card"
        fileList={files}
        multiple
        beforeUpload={before}
        customRequest={async ({ file, onSuccess, onError }) => {
          setBusy((n) => n + 1)
          try {
            const url = await uploadImage(file as File, purpose)
            // 用最新的值追加，几张图同时上传时不会互相覆盖
            const next = [...latest.current, url].slice(0, max)
            latest.current = next
            onChange?.(next)
            onSuccess?.(url)
          } catch (e) {
            message.error(errMsg(e))
            onError?.(e as Error)
          } finally {
            setBusy((n) => n - 1)
          }
        }}
        onRemove={(f) => onChange?.(list.filter((u) => u !== f.url))}
        onPreview={(f) => setPreview(f.url || '')}
      >
        {list.length + busy < max && (
          <div>
            <PlusOutlined />
            <div style={{ marginTop: 4 }}>{busy ? '上传中' : '上传图片'}</div>
          </div>
        )}
      </Upload>
      {preview && <Image style={{ display: 'none' }} src={preview} preview={{ open: true, onOpenChange: (v) => !v && setPreview('') }} />}
    </>
  )
}

// ImageUpload 是单张图片（value 是图片地址，空表示没有），用于店铺图标。
export function ImageUpload({ value, onChange, purpose = 'shop' }: { value?: string; onChange?: (v: string) => void; purpose?: 'evidence' | 'shop' }) {
  return <ImagesUpload value={value ? [value] : []} onChange={(v) => onChange?.(v[v.length - 1] || '')} max={1} purpose={purpose} />
}
