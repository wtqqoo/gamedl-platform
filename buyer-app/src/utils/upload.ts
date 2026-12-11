import { api } from '@/api'
import { ApiError } from './request'

const TYPES: Record<string, string> = { jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', webp: 'image/webp', gif: 'image/gif' }

export interface PickedImage {
  path: string
  type: string
}

// 选图：网页端能拿到文件类型，App 端按扩展名判断。服务端会校验类型和内容是否一致。
export function chooseImages(count: number) {
  return new Promise<PickedImage[]>((resolve) => {
    uni.chooseImage({
      count,
      sizeType: ['compressed'],
      sourceType: ['album', 'camera'],
      success: (r) => {
        const files = (Array.isArray(r.tempFiles) ? r.tempFiles : [r.tempFiles]) as any[]
        resolve(
          files.map((f, i) => {
            const path = f.path || (r.tempFilePaths as string[])[i]
            let type = typeof f.type === 'string' && f.type.startsWith('image/') ? f.type : ''
            if (!type) {
              const ext = String(f.name || path).split('?')[0].split('.').pop()?.toLowerCase() || ''
              type = TYPES[ext] || 'image/jpeg'
            }
            return { path, type }
          }),
        )
      },
      fail: () => resolve([]),
    })
  })
}

// 直传：先向后端要上传表单，再把文件直接传到对象存储，返回给业务接口用的 file_url
export async function uploadImage(img: PickedImage, purpose: 'evidence' | 'shop' = 'evidence') {
  const form = await api.uploadForm(purpose, img.type)
  await new Promise<void>((resolve, reject) => {
    uni.uploadFile({
      url: form.url,
      filePath: img.path,
      name: 'file',
      formData: form.fields,
      success: (r) => (r.statusCode >= 200 && r.statusCode < 300 ? resolve() : reject(new ApiError(r.statusCode, '图片上传失败，请换一张试试'))),
      fail: () => reject(new ApiError(0, '图片上传失败，请检查网络')),
    })
  })
  return form.file_url
}
