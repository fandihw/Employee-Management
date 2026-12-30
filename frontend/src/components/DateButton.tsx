import { Calendar } from 'lucide-react'
import { formatDateLong } from '../lib/format'

export function DateButton({
  value,
  onChange,
  max,
}: {
  value: string
  onChange: (value: string) => void
  max?: string
}) {
  return (
    <label className="focus-within:ring-2 focus-within:ring-accent/40 relative flex h-11 cursor-pointer items-center gap-2.5 rounded-lg border border-line bg-card px-3.5 text-[13px] font-medium text-ink transition-colors hover:border-[#3a3d45]">
      <Calendar size={15} className="text-ink-2" />
      <span className="whitespace-nowrap">{formatDateLong(value)}</span>
      <input
        type="date"
        value={value}
        max={max}
        onChange={(event) => {
          if (event.target.value) onChange(event.target.value)
        }}
        className="absolute inset-0 h-full w-full cursor-pointer opacity-0"
        aria-label="Pilih tanggal"
      />
    </label>
  )
}
