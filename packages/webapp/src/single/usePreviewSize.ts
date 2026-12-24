import useBodyDimensions from '../utils/useBodyDimensions'

export function usePreviewSize() {
  const {height, width} = useBodyDimensions()
  return Math.max(width, height) * (window.devicePixelRatio || 1)
}
