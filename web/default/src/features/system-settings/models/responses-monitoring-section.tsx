/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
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
import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const monitoringSchema = z.object({
  responses_session: z.object({
    enabled: z.boolean(),
    ttl_minutes: z.coerce.number().min(1).max(1440),
    cleanup_interval_minutes: z.coerce.number().min(1).max(60),
    max_sessions_per_user: z.coerce.number().min(1).max(10000),
    archive_after_hours: z.coerce.number().min(1).max(720),
  }),
})

type MonitoringFormValues = z.output<typeof monitoringSchema>

type ResponsesMonitoringSectionProps = {
  defaultValues: Record<string, any>
}

export function ResponsesMonitoringSection({
  defaultValues,
}: ResponsesMonitoringSectionProps) {
  const { t } = useTranslation()
  const { updateOption, isLoading: isSaving } = useUpdateOption()
  const [hasChanges, setHasChanges] = useState(false)

  const form = useForm<MonitoringFormValues>({
    resolver: zodResolver(monitoringSchema),
    defaultValues: {
      responses_session: {
        enabled:
          defaultValues['responses_session.enabled'] !== undefined
            ? String(defaultValues['responses_session.enabled']) === 'true'
            : true,
        ttl_minutes:
          Number(defaultValues['responses_session.ttl_minutes']) || 30,
        cleanup_interval_minutes:
          Number(defaultValues['responses_session.cleanup_interval_minutes']) ||
          5,
        max_sessions_per_user:
          Number(defaultValues['responses_session.max_sessions_per_user']) ||
          100,
        archive_after_hours:
          Number(defaultValues['responses_session.archive_after_hours']) || 24,
      },
    },
  })

  useEffect(() => {
    const subscription = form.watch(() => setHasChanges(true))
    return () => subscription.unsubscribe()
  }, [form])

  const onSubmit = useCallback(
    async (data: MonitoringFormValues) => {
      const updates: Record<string, string> = {}
      const session = data.responses_session

      for (const [key, value] of Object.entries(session)) {
        updates[`responses_session.${key}`] = String(value)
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
    [updateOption, t]
  )

  return (
    <SettingsSection title={t('Responses Session Management')}>
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className='space-y-6'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={isSaving}
          />

          <SettingsForm title={t('Session Storage')} gap='sm'>
            <FormField
              control={form.control}
              name='responses_session.enabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Enable session persistence')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Store conversation sessions for Responses API to support previous_response_id references.'
                      )}
                    </FormDescription>
                  </SettingsSwitchContent>
                  <FormControl>
                    <input
                      type='hidden'
                      name={field.name}
                      value={String(field.value)}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />

            <SettingsSwitchContent
              visible={form.watch('responses_session.enabled')}
            >
              <FormField
                control={form.control}
                name='responses_session.ttl_minutes'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Session TTL (minutes)')}</FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={1440} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'How long sessions are kept before automatic expiration. Default: 30 minutes.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='responses_session.cleanup_interval_minutes'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>
                      {t('Cleanup interval (minutes)')}
                    </FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={60} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'How often the system checks for and removes expired sessions.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='responses_session.max_sessions_per_user'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>
                      {t('Max sessions per user')}
                    </FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={10000} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Maximum number of active sessions each user can have. Oldest sessions are removed when exceeded.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='responses_session.archive_after_hours'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>
                      {t('Archive after (hours)')}
                    </FormLabel>
                    <FormControl>
                      <Input type='number' min={1} max={720} {...field} />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Sessions older than this are archived to cold storage. Set to 0 to disable archiving.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SettingsSwitchContent>
          </SettingsForm>
        </form>
      </Form>
    </SettingsSection>
  )
}
