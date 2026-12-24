export const OPEN_SEARCH = 'open-search'

/** 어느 화면에서든 위 막대의 검색 창을 연다. */
export const openSearch = () => window.dispatchEvent(new Event(OPEN_SEARCH))
