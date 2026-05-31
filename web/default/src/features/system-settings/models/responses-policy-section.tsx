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
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
import { Separator } from '@/components/ui/separator'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { StatusBadge } from '@/components/status-badge'
import {
  SettingsControlChildren,
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const modelPatternsPlaceholder = `^gpt-4o.*$
^gpt-5.*$
^claude-3.*$`

const policySchema = z.object({
  chat_to_responses: z.object({
    enabled: z.boolean(),
    all_channels: z.boolean(),
    channel_ids: z.string(),
    channel_types: z.string(),
    model_patterns: z.string(),
  }),
  responses_to_chat: z.object({
    enabled: z.boolean(),
    all_channels: z.boolean(),
    channel_ids: z.string(),
    channel_types: z.string(),
    model_patterns: z.string(),
  }),
})

type PolicyFormValues = z.output<typeof policySchema>

type ResponsesPolicySectionProps = {
  defaultValues: {
    'global.chat_completions_to_responses_policy': string
    'global.responses_to_chat_completions_policy': string
  }
}

function parsePolicyJson(raw: string) {
  const trimmed = (raw ?? '').toString().trim()
  if (!trimmed) return {}
  try {
    return JSON.parse(trimmed)
  } catch {
    return {}
  }
}

function serializeIntArray(value: string): number[] | undefined {
  const trimmed = value.trim()
  if (!trimmed) return undefined
  return trimmed
    .split(',')
    .map((s) => parseInt(s.trim(), 10))
    .filter((n) => !Number.isNaN(n))
}

function buildFormDefaults(
  defaults: ResponsesPolicySectionProps['defaultValues']
): PolicyFormValues {
  const c2r = parsePolicyJson(
    defaults['global.chat_completions_to_responses_policy']
  )
  const r2c = parsePolicyJson(
    defaults['global.responses_to_chat_completions_policy']
  )

  return {
    chat_to_responses: {
      enabled: Boolean(c2r.enabled),
      all_channels: Boolean(c2r.all_channels),
      channel_ids: Array.isArray(c2r.channel_ids)
        ? c2r.channel_ids.join(', ')
        : '',
      channel_types: Array.isArray(c2r.channel_types)
        ? c2r.channel_types.join(', ')
        : '',
      model_patterns: Array.isArray(c2r.model_patterns)
        ? c2r.model_patterns.join('\n')
        : '',
    },
    responses_to_chat: {
      enabled: Boolean(r2c.enabled),
      all_channels: Boolean(r2c.all_channels),
      channel_ids: Array.isArray(r2c.channel_ids)
        ? r2c.channel_ids.join(', ')
        : '',
      channel_types: Array.isArray(r2c.channel_types)
        ? r2c.channel_types.join(', ')
        : '',
      model_patterns: Array.isArray(r2c.model_patterns)
        ? r2c.model_patterns.join('\n')
        : '',
    },
  }
}

function flattenPolicyValues(values: PolicyFormValues) {
  const c2rChannels = serializeIntArray(values.chat_to_responses.channel_ids)
  const c2rTypes = serializeIntArray(values.chat_to_responses.channel_types)
  const c2rPatterns = values.chat_to_responses.model_patterns
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean)

  const r2cChannels = serializeIntArray(values.responses_to_chat.channel_ids)
  const r2cTypes = serializeIntArray(values.responses_to_chat.channel_types)
  const r2cPatterns = values.responses_to_chat.model_patterns
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean)

  const c2rPolicy: Record<string, unknown> = {
    enabled: values.chat_to_responses.enabled,
  }
  if (values.chat_to_responses.enabled) {
    c2rPolicy.all_channels = values.chat_to_responses.all_channels
    if (!values.chat_to_responses.all_channels) {
      if (c2rChannels?.length) c2rPolicy.channel_ids = c2rChannels
      if (c2rTypes?.length) c2rPolicy.channel_types = c2rTypes
    }
    if (c2rPatterns.length) c2rPolicy.model_patterns = c2rPatterns
  }

  const r2cPolicy: Record<string, unknown> = {
    enabled: values.responses_to_chat.enabled,
  }
  if (values.responses_to_chat.enabled) {
    r2cPolicy.all_channels = values.responses_to_chat.all_channels
    if (!values.responses_to_chat.all_channels) {
      if (r2cChannels?.length) r2cPolicy.channel_ids = r2cChannels
      if (r2cTypes?.length) r2cPolicy.channel_types = r2cTypes
    }
    if (r2cPatterns.length) r2cPolicy.model_patterns = r2cPatterns
  }

  return {
    'global.chat_completions_to_responses_policy': JSON.stringify(
      c2rPolicy,
      null,
      2
    ),
    'global.responses_to_chat_completions_policy': JSON.stringify(
      r2cPolicy,
      null,
      2
    ),
  }
}

export function ResponsesPolicySection({
  defaultValues,
}: ResponsesPolicySectionProps) {
  const { t } = useTranslation()
  const { updateOption, isLoading: isSaving } = useUpdateOption()
  const [hasChanges, setHasChanges] = useState(false)

  const formDefaults = buildFormDefaults(defaultValues)

  const form = useForm<PolicyFormValues>({
    resolver: zodResolver(policySchema),
    defaultValues: formDefaults,
  })

  useEffect(() => {
    form.reset(formDefaults)
  }, [formDefaults, form])

  useEffect(() => {
    const subscription = form.watch(() => setHasChanges(true))
    return () => subscription.unsubscribe()
  }, [form])

  const c2rEnabled = form.watch('chat_to_responses.enabled')
  const c2rAllChannels = form.watch('chat_to_responses.all_channels')
  const r2cEnabled = form.watch('responses_to_chat.enabled')
  const r2cAllChannels = form.watch('responses_to_chat.all_channels')

  const onSubmit = useCallback(
    async (values: PolicyFormValues) => {
      const flattened = flattenPolicyValues(values)
      const defaults = flattenPolicyValues(formDefaults)

      let success = true
      for (const [key, value] of Object.entries(flattened)) {
        if (value !== defaults[key as keyof typeof defaults]) {
          const ok = await updateOption(key, value)
          if (!ok) success = false
        }
      }

      if (success) {
        toast.success(t('Settings saved successfully'))
        setHasChanges(false)
      }
    },
    [formDefaults, updateOption, t]
  )

  return (
    <SettingsSection title={t('Responses API Policy')}>
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className='space-y-6'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={isSaving}
          />

          {/* ChatCompletions -> Responses */}
          <div className='space-y-4'>
            <div className='flex items-center gap-2'>
              <h3 className='text-base font-semibold'>
                {t('ChatCompletions → Responses')}
              </h3>
              <StatusBadge
                label={t('Preview')}
                variant='neutral'
                copyable={false}
              />
            </div>

            <Alert>
              <AlertTitle>{t('Warning')}</AlertTitle>
              <AlertDescription>
                {t(
                  'This feature is experimental. Configuration format and behavior may change.'
                )}
              </AlertDescription>
            </Alert>

            <FormField
              control={form.control}
              name='chat_to_responses.enabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>
                      {t('Enable ChatCompletions to Responses routing')}
                    </FormLabel>
                    <FormDescription>
                      {t(
                        'Automatically convert ChatCompletions requests to Responses API format for compatible upstream providers.'
                      )}
                    </FormDescription>
                  </SettingsSwitchContent>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />

            {c2rEnabled && (
              <SettingsControlGroup>
                <FormField
                  control={form.control}
                  name='chat_to_responses.all_channels'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Apply to all channels')}</FormLabel>
                        <FormDescription>
                          {t(
                            'When enabled, all channels will be affected. When disabled, you can specify specific channel IDs or types.'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                {!c2rAllChannels && (
                  <SettingsControlChildren>
                    <div className='grid gap-4 md:grid-cols-2'>
                      <FormField
                        control={form.control}
                        name='chat_to_responses.channel_ids'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Channel IDs')}</FormLabel>
                            <FormControl>
                              <Input
                                placeholder={t('e.g. 1, 2, 3')}
                                {...field}
                              />
                            </FormControl>
                            <FormDescription>
                              {t('Comma-separated list of channel IDs')}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                      <FormField
                        control={form.control}
                        name='chat_to_responses.channel_types'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Channel Types')}</FormLabel>
                            <FormControl>
                              <Input
                                placeholder={t('e.g. 0, 1')}
                                {...field}
                              />
                            </FormControl>
                            <FormDescription>
                              {t('Comma-separated list of channel type IDs')}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    </div>
                  </SettingsControlChildren>
                )}

                <FormField
                  control={form.control}
                  name='chat_to_responses.model_patterns'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Model Patterns (regex)')}</FormLabel>
                      <FormControl>
                        <Textarea
                          rows={4}
                          placeholder={modelPatternsPlaceholder}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'One regex pattern per line. Models matching any pattern will be routed through this policy.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsControlGroup>
            )}
          </div>

          <Separator />

          {/* Responses -> ChatCompletions */}
          <div className='space-y-4'>
            <div className='flex items-center gap-2'>
              <h3 className='text-base font-semibold'>
                {t('Responses → ChatCompletions')}
              </h3>
              <StatusBadge
                label={t('Preview')}
                variant='neutral'
                copyable={false}
              />
            </div>

            <Alert>
              <AlertTitle>{t('Warning')}</AlertTitle>
              <AlertDescription>
                {t(
                  'Enabling this will convert Responses API requests to Chat Completions for upstream providers that do not support the Responses API.'
                )}
              </AlertDescription>
            </Alert>

            <FormField
              control={form.control}
              name='responses_to_chat.enabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>
                      {t('Enable Responses to ChatCompletions routing')}
                    </FormLabel>
                    <FormDescription>
                      {t(
                        'Forward /v1/responses requests to upstream /v1/chat/completions endpoint and convert responses back.'
                      )}
                    </FormDescription>
                  </SettingsSwitchContent>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />

            {r2cEnabled && (
              <SettingsControlGroup>
                <FormField
                  control={form.control}
                  name='responses_to_chat.all_channels'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Apply to all channels')}</FormLabel>
                        <FormDescription>
                          {t(
                            'When enabled, all channels will be affected. When disabled, you can specify specific channel IDs or types.'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                {!r2cAllChannels && (
                  <SettingsControlChildren>
                    <div className='grid gap-4 md:grid-cols-2'>
                      <FormField
                        control={form.control}
                        name='responses_to_chat.channel_ids'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Channel IDs')}</FormLabel>
                            <FormControl>
                              <Input
                                placeholder={t('e.g. 1, 2, 3')}
                                {...field}
                              />
                            </FormControl>
                            <FormDescription>
                              {t('Comma-separated list of channel IDs')}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                      <FormField
                        control={form.control}
                        name='responses_to_chat.channel_types'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>{t('Channel Types')}</FormLabel>
                            <FormControl>
                              <Input
                                placeholder={t('e.g. 0, 1')}
                                {...field}
                              />
                            </FormControl>
                            <FormDescription>
                              {t('Comma-separated list of channel type IDs')}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    </div>
                  </SettingsControlChildren>
                )}

                <FormField
                  control={form.control}
                  name='responses_to_chat.model_patterns'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Model Patterns (regex)')}</FormLabel>
                      <FormControl>
                        <Textarea
                          rows={4}
                          placeholder={modelPatternsPlaceholder}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'One regex pattern per line. Models matching any pattern will be routed through this policy.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsControlGroup>
            )}
          </div>

          <Separator />

          {/* Live Preview */}
          <div className='space-y-3'>
            <h3 className='text-base font-semibold'>
              {t('Configuration Preview')}
            </h3>
            <div className='grid gap-4 md:grid-cols-2'>
              <div className='space-y-2'>
                <p className='text-sm font-medium'>
                  {t('ChatCompletions → Responses Policy')}
                </p>
                <pre className='bg-muted overflow-x-auto rounded-lg p-3 text-xs'>
                  {JSON.stringify(
                    flattenPolicyValues(form.getValues())[
                      'global.chat_completions_to_responses_policy'
                    ]
                      ? JSON.parse(
                          flattenPolicyValues(form.getValues())[
                            'global.chat_completions_to_responses_policy'
                          ]
                        )
                      : {},
                    null,
                    2
                  )}
                </pre>
              </div>
              <div className='space-y-2'>
                <p className='text-sm font-medium'>
                  {t('Responses → ChatCompletions Policy')}
                </p>
                <pre className='bg-muted overflow-x-auto rounded-lg p-3 text-xs'>
                  {JSON.stringify(
                    flattenPolicyValues(form.getValues())[
                      'global.responses_to_chat_completions_policy'
                    ]
                      ? JSON.parse(
                          flattenPolicyValues(form.getValues())[
                            'global.responses_to_chat_completions_policy'
                          ]
                        )
                      : {},
                    null,
                    2
                  )}
                </pre>
              </div>
            </div>
          </div>
        </form>
      </Form>
    </SettingsSection>
  )
}
