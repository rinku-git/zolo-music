import { useId } from 'react'

// Mismas proporciones que ZoloWaveMark en la app Android.
const WAVE_BARS = [0.22, 0.4, 0.66, 0.92, 0.58, 0.9, 0.62, 0.38, 0.2]

export function ZoloWave({ className = '' }: { className?: string }) {
  const gradientId = useId().replace(/:/g, '')
  const width = 58
  const height = 44
  const gap = 4
  const barWidth = (width - gap * (WAVE_BARS.length - 1)) / WAVE_BARS.length
  return (
    <svg viewBox={`0 0 ${width} ${height}`} className={className} role="img" aria-label="Zolo">
      <defs>
        <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#FFE873" />
          <stop offset="100%" stopColor="#FFD700" />
        </linearGradient>
      </defs>
      {WAVE_BARS.map((factor, index) => {
        const barHeight = height * factor
        return (
          <rect
            key={index}
            x={index * (barWidth + gap)}
            y={(height - barHeight) / 2}
            width={barWidth}
            height={barHeight}
            rx={barWidth / 2}
            fill={`url(#${gradientId})`}
          />
        )
      })}
    </svg>
  )
}

// Isotipo circular: fondo grafito cálido, borde dorado y la onda de audio.
export function ZoloMark({
  size = 'md',
  glow = false,
}: {
  size?: 'sm' | 'md' | 'lg'
  glow?: boolean
}) {
  const dims = size === 'sm' ? 'h-10 w-10' : size === 'lg' ? 'h-28 w-28' : 'h-12 w-12'
  return (
    <span className={`relative inline-flex shrink-0 items-center justify-center ${dims}`}>
      {glow && (
        <span
          aria-hidden
          className="pointer-events-none absolute -inset-8 rounded-full bg-[radial-gradient(circle,rgba(255,215,0,0.26)_0%,rgba(255,215,0,0.08)_45%,transparent_72%)]"
        />
      )}
      <span
        className={`relative flex h-full w-full items-center justify-center rounded-full border-2 border-zolo-gold bg-[radial-gradient(circle_at_center,#1d190a,#101010)] ${
          glow ? 'shadow-[0_0_36px_rgba(255,215,0,0.35)]' : ''
        }`}
      >
        <ZoloWave className={glow ? 'h-[42%] w-[58%]' : 'h-[44%] w-[56%]'} />
      </span>
    </span>
  )
}

export function ZoloWordmark({ className = '' }: { className?: string }) {
  return (
    <span
      className={`bg-gradient-to-b from-zolo-gold-bright to-zolo-gold bg-clip-text font-extrabold tracking-tight text-transparent ${className}`}
    >
      Zolo
    </span>
  )
}
