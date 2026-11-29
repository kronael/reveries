import { act, fireEvent } from '@testing-library/react'
import { render } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { userEvent } from 'vitest/browser'
import { Zoomable } from './Zoomable'

/** Vertical gestures at fit are swipes; a zoomed photo pans. */
it('swipes vertically at fit, pans when zoomed and leaves the wheel at fit to the page', async () => {
  const swipe = vi.fn()
  const view = render(<div style={{width: 400, height: 300}}>
    <Zoomable childWidth={1200} childHeight={800} onSwipe={swipe} onZoom={() => {}}>
      <img alt="Test photo" /></Zoomable></div>)
  const node = view.container.querySelector<HTMLElement>('.zoomable')!
  vi.spyOn(node, 'setPointerCapture').mockImplementation(() => {})
  const down = (x: number, y: number) => fireEvent.pointerDown(node,
    {pointerId: 1, clientX: x, clientY: y})
  const up = (x: number, y: number) => fireEvent.pointerUp(node,
    {pointerId: 1, clientX: x, clientY: y})
  act(() => { down(200, 250); up(200, 100) })
  expect(swipe).toHaveBeenLastCalledWith('up')
  act(() => { down(200, 100); up(200, 250) })
  expect(swipe).toHaveBeenLastCalledWith('down')
  act(() => { down(100, 100); up(160, 160) })
  expect(swipe).toHaveBeenCalledTimes(2)
  const image = node.querySelector<HTMLElement>('.zoomable-image')!
  act(() => {
    fireEvent.wheel(node, {deltaY: 100})
    fireEvent.wheel(node, {deltaY: -100})
    fireEvent.wheel(node, {deltaY: 100, ctrlKey: true})
  })
  expect(swipe).toHaveBeenCalledTimes(2)
  expect(image.style.transform).toBe('translate(0px, 0px) scale(1)')
  await userEvent.dblClick(node)
  expect(image.style.transform).toBe('translate(0px, 0px) scale(4)')
  act(() => {
    down(200, 250)
    fireEvent.pointerMove(node, {pointerId: 1, clientX: 200, clientY: 100})
    up(200, 100)
  })
  expect(image.style.transform).toBe('translate(0px, -150px) scale(4)')
  expect(swipe).toHaveBeenCalledTimes(2)
})

/** Pointer pinch/pan, double-click reset, wheel and swipe retain media navigation. */
it('zooms, pans, resets and swipes with native pointer events', async () => {
  const swipe = vi.fn()
  const zoom = vi.fn()
  const view = render(<div style={{width: 400, height: 300}}>
    <Zoomable childWidth={1200} childHeight={800} onSwipe={swipe} onZoom={zoom}>
      <img alt="Test photo" /></Zoomable></div>)
  const node = view.container.querySelector<HTMLElement>('.zoomable')!
  await userEvent.dblClick(node)
  expect(zoom).toHaveBeenLastCalledWith(4)
  act(() => fireEvent.wheel(node, {deltaY: -100}))
  expect(zoom).toHaveBeenLastCalledWith(4.8)
  await userEvent.dblClick(node)
  expect(zoom).toHaveBeenLastCalledWith(1)
  const down = (id: number, x: number) => fireEvent.pointerDown(node,
    {pointerId: id, clientX: x, clientY: 150})
  const move = (id: number, x: number) => fireEvent.pointerMove(node,
    {pointerId: id, clientX: x, clientY: 150})
  const up = (id: number, x: number) => fireEvent.pointerUp(node,
    {pointerId: id, clientX: x, clientY: 150})
  vi.spyOn(node, 'setPointerCapture').mockImplementation(() => {})
  act(() => { down(1, 100); down(2, 200); move(2, 300) })
  expect(zoom).toHaveBeenLastCalledWith(2)
  act(() => { up(2, 300); move(1, 130) })
  expect(node.querySelector<HTMLElement>('.zoomable-image')!.style.transform).toContain('30px')
  act(() => up(1, 130))
  await userEvent.dblClick(node)
  act(() => { down(1, 300); up(1, 100) })
  expect(swipe).toHaveBeenLastCalledWith('left')
  act(() => { down(1, 100); fireEvent.pointerCancel(node); up(1, 300) })
  expect(swipe).toHaveBeenCalledTimes(1)
})
