import { toast } from 'vue-sonner'
import { errorText } from '@/composables/useTask'
import { backend } from '@/services/backend'

/** Copy and save helpers that always say what happened. */
export function useOutput() {
  async function copy(text: string, what: string) {
    try {
      await backend.copy(text)
      toast.success(`${what} copied`)
    } catch (error) {
      toast.error(`Could not copy: ${errorText(error)}`)
    }
  }
  async function save(name: string, content: string) {
    try {
      const path = await backend.exportFile(name, content)
      if (path) toast.success('Report saved', { description: path })
    } catch (error) {
      toast.error(`Could not save: ${errorText(error)}`)
    }
  }
  return { copy, save }
}
