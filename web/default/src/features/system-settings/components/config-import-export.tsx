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
import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'
import { useUpdateOption } from '../hooks/use-update-option'

type ConfigImportExportProps = {
  keys: string[]
  label?: string
}

export function ConfigImportExport({ keys, label }: ConfigImportExportProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const [importOpen, setImportOpen] = useState(false)
  const [importText, setImportText] = useState('')
  const [isImporting, setIsImporting] = useState(false)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const handleExport = useCallback(() => {
    const options = JSON.parse(
      localStorage.getItem('system-options-cache') || '[]'
    )
    const exportData: Record<string, string> = {}
    for (const opt of options) {
      if (keys.includes(opt.key)) {
        exportData[opt.key] = opt.value
      }
    }

    const blob = new Blob([JSON.stringify(exportData, null, 2)], {
      type: 'application/json',
    })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `responses-api-config-${new Date().toISOString().slice(0, 10)}.json`
    a.click()
    URL.revokeObjectURL(url)

    toast.success(t('Configuration exported successfully'))
  }, [keys, t])

  const handleImportFile = useCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      const file = event.target.files?.[0]
      if (!file) return

      const reader = new FileReader()
      reader.onload = (e) => {
        const text = e.target?.result
        if (typeof text === 'string') {
          setImportText(text)
          setImportOpen(true)
        }
      }
      reader.readAsText(file)
      event.target.value = ''
    },
    []
  )

  const handleImport = useCallback(async () => {
    let data: Record<string, string>
    try {
      data = JSON.parse(importText)
    } catch {
      toast.error(t('Invalid JSON format'))
      return
    }

    const validKeys = keys.filter((key) => key in data)
    if (validKeys.length === 0) {
      toast.error(t('No matching configuration keys found'))
      return
    }

    setIsImporting(true)
    let success = true
    for (const key of validKeys) {
      const ok = await updateOption.mutateAsync({ key, value: data[key] })
      if (!ok) success = false
    }

    setIsImporting(false)
    if (success) {
      toast.success(
        t('Imported {{count}} configuration(s)', { count: validKeys.length })
      )
      setImportOpen(false)
      setImportText('')
    }
  }, [importText, keys, updateOption, t])

  return (
    <>
      <div className='flex items-center gap-2'>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={handleExport}
        >
          {label ?? t('Export Configuration')}
        </Button>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() => fileInputRef.current?.click()}
        >
          {t('Import Configuration')}
        </Button>
        <input
          ref={fileInputRef}
          type='file'
          accept='.json'
          className='hidden'
          onChange={handleImportFile}
        />
      </div>

      <Dialog open={importOpen} onOpenChange={setImportOpen}>
        <DialogContent className='max-w-2xl'>
          <DialogHeader>
            <DialogTitle>{t('Import Configuration')}</DialogTitle>
            <DialogDescription>
              {t(
                'Paste your configuration JSON below. Only keys matching the current section will be imported.'
              )}
            </DialogDescription>
          </DialogHeader>
          <Textarea
            rows={12}
            value={importText}
            onChange={(e) => setImportText(e.target.value)}
            placeholder='{\n  "key": "value"\n}'
            className='font-mono text-xs'
          />
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => setImportOpen(false)}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              onClick={handleImport}
              disabled={isImporting || !importText.trim()}
            >
              {isImporting ? t('Importing...') : t('Import')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

type ConfigValidationIndicatorProps = {
  values: Record<string, any>
  schema?: Record<string, (value: any) => boolean>
}

export function ConfigValidationIndicator({
  values,
  schema,
}: ConfigValidationIndicatorProps) {
  const { t } = useTranslation()
  const [showDetails, setShowDetails] = useState(false)

  const errors: string[] = []
  if (schema) {
    for (const [key, validate] of Object.entries(schema)) {
      if (values[key] !== undefined && !validate(values[key])) {
        errors.push(key)
      }
    }
  }

  if (errors.length === 0) return null

  return (
    <div className='flex items-center gap-2'>
      <button
        type='button'
        className='text-destructive flex items-center gap-1 text-sm'
        onClick={() => setShowDetails(!showDetails)}
      >
        <span className='inline-block h-2 w-2 rounded-full bg-red-500' />
        {t('{{count}} validation error(s)', { count: errors.length })}
      </button>
      {showDetails && (
        <ul className='text-destructive list-inside list-disc text-xs'>
          {errors.map((key) => (
            <li key={key}>{key}</li>
          ))}
        </ul>
      )}
    </div>
  )
}
