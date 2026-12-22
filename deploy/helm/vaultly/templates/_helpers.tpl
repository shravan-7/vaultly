{{/* A CronJob's name may have 52 characters, "-backup" included. */}}
{{- define "vaultly.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}
{{- .Release.Name | trunc 45 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 45 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{/* Call with (list $ "api"). */}}
{{- define "vaultly.selector" -}}
{{- $ := index . 0 -}}
app.kubernetes.io/name: {{ $.Chart.Name }}
app.kubernetes.io/instance: {{ $.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end -}}

{{- define "vaultly.labels" -}}
{{- $ := index . 0 -}}
{{ include "vaultly.selector" . }}
app.kubernetes.io/version: {{ $.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $.Release.Service }}
helm.sh/chart: {{ printf "%s-%s" $.Chart.Name $.Chart.Version | replace "+" "_" }}
{{- end -}}

{{- define "vaultly.image" -}}
{{- $ := index . 0 -}}
image: {{ printf "%s-%s:%s" $.Values.image.prefix (index . 1) ($.Values.image.tag | default $.Chart.AppVersion) | quote }}
imagePullPolicy: {{ $.Values.image.pullPolicy }}
{{- end -}}

{{- define "vaultly.url" -}}
{{- $url := required "url is required: the address people open, e.g. https://vault.example.com" .Values.url | trimSuffix "/" -}}
{{- if not (regexMatch "^https?://[^/]+$" $url) -}}
{{- fail (printf "url must be like https://vault.example.com, not %s" $url) -}}
{{- end -}}
{{- $url -}}
{{- end -}}

{{/* What every pod has: no Kubernetes credentials, no root. */}}
{{- define "vaultly.podSecurity" -}}
automountServiceAccountToken: false
# Or a Service called "app" would set APP_PORT.
enableServiceLinks: false
{{- with .root.Values.image.pullSecrets }}
imagePullSecrets: {{- toYaml . | nindent 2 }}
{{- end }}
securityContext:
  runAsNonRoot: true
  runAsUser: {{ .user }}
  runAsGroup: {{ .user }}
  fsGroup: {{ .user }}
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile: { type: RuntimeDefault }
{{- end -}}

{{- define "vaultly.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: { drop: [ALL] }
{{- end -}}

{{/* Placement of the migration and backup jobs. */}}
{{- define "vaultly.jobPlacement" -}}
{{- range $k := list "nodeSelector" "tolerations" "affinity" }}
{{- with index $.Values.jobs $k }}
{{ $k }}: {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}
{{- end -}}

{{/* Placement: the component's own, or replicas on different nodes. */}}
{{- define "vaultly.placement" -}}
{{- $ := index . 0 -}}{{- $name := index . 1 -}}{{- $v := index $.Values $name -}}
{{- with $v.nodeSelector }}
nodeSelector: {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $v.tolerations }}
tolerations: {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $v.affinity }}
affinity: {{- toYaml . | nindent 2 }}
{{- end }}
topologySpreadConstraints:
  - maxSkew: 1
    topologyKey: kubernetes.io/hostname
    whenUnsatisfiable: ScheduleAnyway
    labelSelector:
      matchLabels: {{- include "vaultly.selector" . | nindent 8 }}
{{- end -}}

{{- define "vaultly.exportStorage" -}}
{{- if eq .Values.exports.storage "volume" -}}local
{{- else if eq .Values.exports.storage "s3" -}}s3
{{- else -}}{{- fail "exports.storage must be volume or s3" -}}
{{- end -}}
{{- end -}}

{{- define "vaultly.exportClaim" -}}
{{- .Values.exports.volume.existingClaim | default (printf "%s-exports" (include "vaultly.fullname" .)) -}}
{{- end -}}

{{- define "vaultly.exportVolume" -}}
{{- if eq .Values.exports.storage "volume" }}
- name: exports
  persistentVolumeClaim: { claimName: {{ include "vaultly.exportClaim" . }} }
{{- end }}
{{- end -}}

{{- define "vaultly.exportMount" -}}
{{- if eq .Values.exports.storage "volume" }}
- { name: exports, mountPath: /var/lib/vaultly/exports }
{{- end }}
{{- end -}}

{{/* Who the pods that hold the master keys are, to a cloud's KMS. */}}
{{- define "vaultly.serviceAccount" -}}
{{- with .Values.serviceAccountName }}
serviceAccountName: {{ . }}
{{- end }}
{{- end -}}

{{/* A token that only Vault accepts, to sign in with VAULT_K8S_ROLE. */}}
{{- define "vaultly.vaultVolume" -}}
{{- if get .Values.config "VAULT_K8S_ROLE" }}
- name: vault-token
  projected:
    sources:
      - serviceAccountToken: { path: token, audience: vault, expirationSeconds: 600 }
{{- end }}
{{- end -}}

{{- define "vaultly.vaultMount" -}}
{{- if get .Values.config "VAULT_K8S_ROLE" }}
- { name: vault-token, mountPath: /var/run/secrets/vaultly-vault, readOnly: true }
{{- end }}
{{- end -}}

{{/* The environment of the API and the worker. */}}
{{- define "vaultly.serverEnv" -}}
envFrom:
  - configMapRef: { name: {{ include "vaultly.fullname" . }} }
  - secretRef: { name: {{ .Values.secrets.app }} }
{{- end -}}
