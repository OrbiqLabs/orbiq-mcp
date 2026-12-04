// The tag toolbar inserts into whichever speaker block had focus last.
import { shallowRef } from 'vue'

export interface EditorHandle {
  key: number
  insert(tag: string, scope: boolean): void
  focus(): void
}

export const activeEditor = shallowRef<EditorHandle | null>(null)
