// DeskTopBar is the neutral header with a hairline inside the canvas card: the
// breadcrumb on the left at every depth, then the Build/View switch, theme, notifications and the user menu on
// the right. The sidebar owns Search from 640 px up. Below 640 px the bar keeps
// the mark, search, notifications and the avatar; the mode switch moves into the user menu.
<script setup lang="ts">
import { Moon, PanelLeft, Search, Sun } from '@/icons'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import WorkspaceMark from '@/components/WorkspaceMark.vue'
import { identity } from '@/identity'
import Crumbs, { type Crumb } from './Crumbs.vue'
import { Button } from '@/components/ui/button'
import type { SessionUser } from '@/types'
import type { ThemeMode } from '@/composables/useTheme'
import type { NotificationTarget } from '@/notifications'
import ModeSwitch from './ModeSwitch.vue'
import NotificationsPopover from './NotificationsPopover.vue'
import UserMenu from './UserMenu.vue'
import type { PreviewState } from '@/composables/usePreview'

defineProps<{ sidebarOpen: boolean; crumbs: Crumb[]; mode: 'build' | 'view'; canBuildDesk: boolean; user: SessionUser | null; isDark: boolean; themeMode: ThemeMode; themeLabel: string; workspaceName: string; preview: PreviewState; previewAllowed: boolean; previewDeniedReason: string }>()
const emit = defineEmits<{ toggleSidebar: []; setMode: ['build' | 'view']; openPalette: []; toggleTheme: []; setTheme: [ThemeMode]; changePassword: []; signOut: []; navigateNotification: [NotificationTarget]; previewSelect: [name: string]; previewExit: []; previewRetry: [] }>()
</script>

<template>
  <header class="bg-background sticky top-0 z-30 flex h-11 shrink-0 items-center gap-2 border-b px-3 min-[640px]:px-4">
    <Tooltip>
      <TooltipTrigger as-child>
        <button class="text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-ring -ml-1 hidden size-8 shrink-0 items-center justify-center rounded-lg outline-none transition-colors focus-visible:ring-2 min-[640px]:flex" :aria-label="sidebarOpen ? 'Collapse sidebar' : 'Expand sidebar'" @click="emit('toggleSidebar')">
          <PanelLeft class="size-4" aria-hidden="true" />
        </button>
      </TooltipTrigger>
      <TooltipContent side="bottom">{{ sidebarOpen ? 'Collapse sidebar' : 'Expand sidebar' }} <kbd class="ml-1 opacity-60">⌘B</kbd></TooltipContent>
    </Tooltip>
    <WorkspaceMark :height="24" class="min-[640px]:hidden" />
    <span class="min-w-0 flex-1 truncate text-sm font-semibold min-[640px]:hidden">{{ identity.displayName || workspaceName || 'Athena' }}</span>
    <Crumbs :crumbs="crumbs" class="min-w-0 flex-1 max-[639px]:hidden" />
    <div class="ml-auto flex shrink-0 items-center gap-1 min-[640px]:gap-2">
      <Button variant="ghost" size="icon-sm" class="min-[640px]:hidden" aria-label="Search pages and actions" @click="emit('openPalette')">
        <Search class="size-4" aria-hidden="true" />
      </Button>
      <ModeSwitch v-if="canBuildDesk" class="hidden min-[640px]:flex" :model-value="mode" @update:model-value="(next) => emit('setMode', next)" />
      <Button variant="ghost" size="icon-sm" class="hidden min-[640px]:inline-flex" :aria-label="`Theme ${themeLabel}, switch theme`" @click="emit('toggleTheme')">
        <component :is="isDark ? Sun : Moon" class="size-4" aria-hidden="true" />
      </Button>
      <NotificationsPopover @navigate="(target) => emit('navigateNotification', target)" />
      <UserMenu v-if="user" :user="user" :is-dark="isDark" :theme-mode="themeMode" :mode="mode" :can-build-desk="canBuildDesk" :preview="preview" :preview-allowed="previewAllowed" :preview-denied-reason="previewDeniedReason" @set-mode="(next) => emit('setMode', next)" @set-theme="(next) => emit('setTheme', next)" @change-password="emit('changePassword')" @sign-out="emit('signOut')" @preview-select="(name) => emit('previewSelect', name)" @preview-exit="emit('previewExit')" @preview-retry="emit('previewRetry')" />
    </div>
  </header>
</template>
