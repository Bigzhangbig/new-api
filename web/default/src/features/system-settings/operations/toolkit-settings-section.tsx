/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation; either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useCallback, useEffect, useState } from 'react'
import * as z from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const toolkitSchema = z.object({
  builtin_toolkit: z.object({
    web_search_enabled: z.boolean(),
    web_search_api_key: z.string(),
    web_search_engine: z.string(),
    web_search_max_results: z.coerce.number().min(1).max(20),
    code_interpreter_enabled: z.boolean(),
    code_interpreter_timeout: z.coerce.number().min(1).max(300),
    file_search_enabled: z.boolean(),
    shell_enabled: z.boolean(),
    shell_timeout: z.coerce.number().min(1).max(60),
    max_tool_loop_iterations: z.coerce.number().min(1).max(50),
  }),
})

type ToolkitFormInput = z.input<typeof toolkitSchema>

interface ToolkitSettingsSectionProps {
  defaultValues: Record<string, any>
}

export function ToolkitSettingsSection({
  defaultValues,
}: ToolkitSettingsSectionProps) {
  const { t } = useTranslation()
  const { updateOption, isLoading: isSaving } = useUpdateOption()
  const [hasChanges, setHasChanges] = useState(false)

  const form = useForm<ToolkitFormInput>({
    resolver: zodResolver(toolkitSchema),
    defaultValues: {
      builtin_toolkit: {
        web_search_enabled:
          defaultValues['builtin_toolkit.web_search_enabled'] ?? false,
        web_search_api_key:
          defaultValues['builtin_toolkit.web_search_api_key'] ?? '',
        web_search_engine:
          defaultValues['builtin_toolkit.web_search_engine'] ?? 'exa',
        web_search_max_results:
          defaultValues['builtin_toolkit.web_search_max_results'] ?? 5,
        code_interpreter_enabled:
          defaultValues['builtin_toolkit.code_interpreter_enabled'] ?? false,
        code_interpreter_timeout:
          defaultValues['builtin_toolkit.code_interpreter_timeout'] ?? 30,
        file_search_enabled:
          defaultValues['builtin_toolkit.file_search_enabled'] ?? false,
        shell_enabled:
          defaultValues['builtin_toolkit.shell_enabled'] ?? false,
        shell_timeout:
          defaultValues['builtin_toolkit.shell_timeout'] ?? 10,
        max_tool_loop_iterations:
          defaultValues['builtin_toolkit.max_tool_loop_iterations'] ?? 10,
      },
    },
  })

  useEffect(() => {
    const subscription = form.watch(() => setHasChanges(true))
    return () => subscription.unsubscribe()
  }, [form])

  const onSubmit = useCallback(
    async (data: ToolkitFormInput) => {
      const updates: Record<string, string> = {}
      const toolkit = data.builtin_toolkit

      for (const [key, value] of Object.entries(toolkit)) {
        updates[`builtin_toolkit.${key}`] = String(value)
      }

      let success = true
      for (const [key, value] of Object.entries(updates)) {
        const ok = await updateOption(key, value)
        if (!ok) success = false
      }

      if (success) {
        toast.success(t('Settings saved successfully'))
        setHasChanges(false)
      }
    },
    [updateOption, t],
  )

  return (
    <SettingsSection
      title={t('Built-in Toolkit')}
      description={t(
        'Configure gateway-side tool execution for Responses API built-in tools',
      )}
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-6">
          {/* Web Search */}
          <SettingsForm title={t('Web Search')} gap="sm">
            <FormField
              control={form.control}
              name="builtin_toolkit.web_search_enabled"
              render={({ field }) => (
                <SettingsSwitchItem
                  label={t('Enable Web Search')}
                  description={t(
                    'Allow models to search the web using Exa API',
                  )}
                >
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />
            <SettingsSwitchContent
              visible={form.watch('builtin_toolkit.web_search_enabled')}
            >
              <FormField
                control={form.control}
                name="builtin_toolkit.web_search_api_key"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Exa API Key')}</FormLabel>
                    <FormControl>
                      <Input
                        type="password"
                        placeholder="exa-..."
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Get your API key from exa.ai')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="builtin_toolkit.web_search_max_results"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Max Results')}</FormLabel>
                    <FormControl>
                      <Input type="number" min={1} max={20} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsSwitchContent>
          </SettingsForm>

          {/* Code Interpreter */}
          <SettingsForm title={t('Code Interpreter')} gap="sm">
            <FormField
              control={form.control}
              name="builtin_toolkit.code_interpreter_enabled"
              render={({ field }) => (
                <SettingsSwitchItem
                  label={t('Enable Code Interpreter')}
                  description={t(
                    'Allow models to execute Python code in a sandboxed environment',
                  )}
                >
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />
            <SettingsSwitchContent
              visible={form.watch(
                'builtin_toolkit.code_interpreter_enabled',
              )}
            >
              <FormField
                control={form.control}
                name="builtin_toolkit.code_interpreter_timeout"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Timeout (seconds)')}</FormLabel>
                    <FormControl>
                      <Input type="number" min={1} max={300} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsSwitchContent>
          </SettingsForm>

          {/* Shell */}
          <SettingsForm title={t('Shell Execution')} gap="sm">
            <FormField
              control={form.control}
              name="builtin_toolkit.shell_enabled"
              render={({ field }) => (
                <SettingsSwitchItem
                  label={t('Enable Shell')}
                  description={t(
                    'Allow models to execute shell commands (use with caution)',
                  )}
                >
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />
            <SettingsSwitchContent
              visible={form.watch('builtin_toolkit.shell_enabled')}
            >
              <FormField
                control={form.control}
                name="builtin_toolkit.shell_timeout"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Timeout (seconds)')}</FormLabel>
                    <FormControl>
                      <Input type="number" min={1} max={60} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsSwitchContent>
          </SettingsForm>

          {/* Agentic Loop */}
          <SettingsForm title={t('Agentic Loop')} gap="sm">
            <FormField
              control={form.control}
              name="builtin_toolkit.max_tool_loop_iterations"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max Iterations')}</FormLabel>
                  <FormControl>
                    <Input type="number" min={1} max={50} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Maximum number of tool execution rounds per request',
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsForm>

          <SettingsPageFormActions>
            <Button type="submit" disabled={!hasChanges || isSaving}>
              {isSaving ? t('Saving...') : t('Save')}
            </Button>
          </SettingsPageFormActions>
        </form>
      </Form>
    </SettingsSection>
  )
}
