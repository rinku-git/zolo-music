export function Logo({ small = false }: { small?: boolean }) {
  return (
    <div className="flex items-center gap-2.5">
      <span className="flex h-9 w-9 items-center justify-center rounded-full border-2 border-zolo-gold bg-[#15120a]">
        <svg viewBox="0 0 58 44" className="h-5 w-7" aria-hidden="true">
          {[22,40,66,92,58,90,62,38,20].map((value, index) => {
            const height = 44 * value / 100
            return <rect key={index} x={index * 6.5} y={(44-height)/2} width="3.2" height={height} rx="1.6" fill="#ffd700" />
          })}
        </svg>
      </span>
      {!small && <span className="bg-gradient-to-b from-zolo-gold-bright to-zolo-gold bg-clip-text text-2xl font-black tracking-tight text-transparent">Zolo</span>}
    </div>
  )
}
