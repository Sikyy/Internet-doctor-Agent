interface Props {
  label: string
  riskLevel: 'low' | 'high'
  onClick?: () => void
}

export default function ActionButton({ label, riskLevel, onClick }: Props) {
  const style = riskLevel === 'low'
    ? 'bg-green-500/20 text-green-400 hover:bg-green-500/30'
    : 'bg-yellow-500/20 text-yellow-400 hover:bg-yellow-500/30'
  return (
    <button className={`px-3 py-1 rounded-md text-xs ${style}`} onClick={onClick}>
      {label}
    </button>
  )
}
