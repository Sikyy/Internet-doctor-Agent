interface Props {
  role: 'user' | 'assistant'
  content: string
  children?: React.ReactNode
}

export default function ChatBubble({ role, content, children }: Props) {
  if (role === 'user') {
    return (
      <div className="flex justify-end mb-4">
        <div className="bg-blue-600/30 rounded-xl rounded-br-sm px-4 py-3 max-w-[80%] text-sm">
          {content}
        </div>
      </div>
    )
  }
  return (
    <div className="flex gap-2 mb-4">
      <div className="w-8 h-8 bg-green-500/20 rounded-full flex items-center justify-center text-sm shrink-0">🩺</div>
      <div className="bg-gray-800 rounded-xl rounded-tl-sm px-4 py-3 max-w-[80%] text-sm">
        <div className="text-gray-300 whitespace-pre-wrap">{content}</div>
        {children}
      </div>
    </div>
  )
}
