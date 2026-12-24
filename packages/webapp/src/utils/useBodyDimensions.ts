import { useEffect, useState } from 'react'

const measure = () => ({width: document.documentElement.clientWidth, height: document.documentElement.clientHeight})

export default function useBodyDimensions() {
  const [size, setSize] = useState(measure)
  useEffect(() => {
    let timer = 0
    const resize = () => { clearTimeout(timer); timer = window.setTimeout(() => setSize(measure()), 100) }
    window.addEventListener('resize', resize)
    return () => { clearTimeout(timer); window.removeEventListener('resize', resize) }
  }, [])
  return size
}
