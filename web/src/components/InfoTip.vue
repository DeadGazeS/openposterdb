<script setup lang="ts">
import { Info } from 'lucide-vue-next'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'

/** A small ⓘ next to a label; the explanation shows in a tooltip. */
defineProps<{ label: string; testid?: string }>()
</script>

<template>
  <TooltipProvider :delay-duration="150">
    <Tooltip>
      <TooltipTrigger as-child>
        <button type="button" class="text-muted-foreground hover:text-foreground" :aria-label="label" :data-testid="testid">
          <Info class="size-3.5" />
        </button>
      </TooltipTrigger>
      <TooltipContent class="max-w-sm text-left space-y-1.5">
        <slot />
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>
