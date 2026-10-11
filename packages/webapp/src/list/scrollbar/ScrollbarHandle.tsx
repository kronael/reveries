import { useRef, useEffect, type Dispatch } from "react"
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import * as icons from '@fortawesome/free-solid-svg-icons'

import { type ScrollbarActions } from "./state"
import { useClientHeight } from "./useClientHeight"

import { useMouseDragging, useTouchDragging} from './useDragging'
import { classNames } from "../../utils/class-names"
import { useClick } from "./useClick"

type ScrollbarHandleVisibility = 'full' | 'partial' | 'hidden'
export interface ScrollbarHandleProps {
  dispatch: Dispatch<ScrollbarActions>,
  top: number,
  visible: ScrollbarHandleVisibility,
  detailText: string,
  showDetail: boolean
}

export const ScrollbarHandle = ({dispatch, top, visible, detailText, showDetail}: ScrollbarHandleProps) => {
  const handleRef = useRef<HTMLDivElement>(null)
  const thumbRef = useRef<HTMLDivElement>(null)
  const upButton = useRef<HTMLButtonElement>(null)
  const downButton = useRef<HTMLButtonElement>(null)

  const mouseDrag = useMouseDragging(handleRef)
  const touchDrag = useTouchDragging(handleRef)

  useClick(upButton, () => dispatch({type: 'pageUp'}))
  useClick(downButton, () => dispatch({type: 'pageDown'}))

  useEffect(() => dispatch({type: 'handleDragging', ...mouseDrag}), [mouseDrag])
  useEffect(() => dispatch({type: 'handleDragging', ...touchDrag}), [touchDrag])

  const handleHeight = useClientHeight(handleRef)
  useEffect(() => dispatch({type: 'handleHeight', handleHeight}), [handleHeight])

  return (
    <>
      <div className={classNames('absolute right-0 mr-1 flex gap-2 items-center justify-center hover:cursor-pointer', {hidden: !visible})} ref={handleRef} style={{top: top}}>
        {detailText && showDetail && <div className={classNames('bg-gray-800/90 px-4 py-2 rounded text-gray-300 text-nowrap')}>{detailText}</div>}
        <div className="flex flex-col gap-1 bg-gray-800 rounded" ref={thumbRef} >
          <button type="button" aria-label="Page up" ref={upButton} className="px-2 py-1 group hover:bg-gray-700 hover:text-gray-300">
            <FontAwesomeIcon icon={icons.faChevronUp} className="text-gray-500 group-hover:text-gray-300"/>
          </button>
          <button type="button" aria-label="Page down" ref={downButton} className="px-2 py-1 group hover:bg-gray-700 hover:text-gray-300">
            <FontAwesomeIcon icon={icons.faChevronDown} className="text-gray-500 group-hover:text-gray-300" />
          </button>
        </div>
      </div>
    </>
  )
}
