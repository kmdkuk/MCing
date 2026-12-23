{{/* Name of the chart. */}}
{{- define "mcing.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Full name of the resources. */}}
{{- define "mcing.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/* Common labels. */}}
{{- define "mcing.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "mcing.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/* Selector labels of the controller Pods. */}}
{{- define "mcing.selectorLabels" -}}
app.kubernetes.io/name: {{ include "mcing.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: controller
{{- end }}

{{/* Name of the service account of the controller. */}}
{{- define "mcing.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "mcing.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/* Name of the Service of the webhook server, within the 63 characters of a Service name. */}}
{{- define "mcing.webhookServiceName" -}}
{{- printf "%s-webhook-service" (include "mcing.fullname" . | trunc 47 | trimSuffix "-") }}
{{- end }}

{{/* Name of the Secret with the certificate of the webhook server. */}}
{{- define "mcing.webhookSecretName" -}}
{{- default (printf "%s-webhook-server-cert" (include "mcing.fullname" .)) .Values.webhook.secretName }}
{{- end }}

{{/* Name of the cert-manager Certificate of the webhook server. */}}
{{- define "mcing.certificateName" -}}
{{- printf "%s-serving-cert" (include "mcing.fullname" .) }}
{{- end }}

{{/* Name of the self-signed cert-manager Issuer, which signs the agent CA. */}}
{{- define "mcing.selfSignedIssuerName" -}}
{{- printf "%s-selfsigned-issuer" (include "mcing.fullname" .) }}
{{- end }}

{{/* Name of the Certificate and the Secret of the CA for mcing-agent. */}}
{{- define "mcing.agentCAName" -}}
{{- printf "%s-agent-ca" (include "mcing.fullname" .) }}
{{- end }}

{{/* Name of the Issuer backed by the CA for mcing-agent. */}}
{{- define "mcing.agentCAIssuerName" -}}
{{- printf "%s-agent-ca-issuer" (include "mcing.fullname" .) }}
{{- end }}

{{/* Name of the Certificate and the Secret of the client certificate of the controller. */}}
{{- define "mcing.agentClientCertName" -}}
{{- printf "%s-agent-client-cert" (include "mcing.fullname" .) }}
{{- end }}

{{/* "true" if the metrics endpoint is enabled, otherwise empty. */}}
{{- define "mcing.metricsEnabled" -}}
{{- if ne .Values.controller.metricsBindAddress "0" }}true{{- end }}
{{- end }}

{{/* Name of the Service of the metrics endpoint, within the 63 characters of a Service name. */}}
{{- define "mcing.metricsServiceName" -}}
{{- printf "%s-metrics-service" (include "mcing.fullname" . | trunc 47 | trimSuffix "-") }}
{{- end }}

{{/* Name of the Certificate and the Secret of the metrics endpoint. */}}
{{- define "mcing.metricsCertName" -}}
{{- printf "%s-metrics-server-cert" (include "mcing.fullname" .) }}
{{- end }}

{{/*
Webhook configuration from files/generated, with the names, the Service
and the CA of this release. Call it with (list . "file name").
*/}}
{{- define "mcing.webhookConfiguration" -}}
{{- $root := index . 0 }}
{{- $config := $root.Files.Get (printf "files/generated/%s" (index . 1)) | fromYaml }}
{{- $metadata := dict "name" (printf "%s-%s" (include "mcing.fullname" $root) $config.metadata.name) "labels" (include "mcing.labels" $root | fromYaml) }}
{{- if $root.Values.webhook.certManager.enabled }}
{{- $_ := set $metadata "annotations" (dict "cert-manager.io/inject-ca-from" (printf "%s/%s" $root.Release.Namespace (include "mcing.certificateName" $root))) }}
{{- end }}
{{- $_ := set $config "metadata" $metadata }}
{{- range $config.webhooks }}
{{- $_ := set .clientConfig.service "name" (include "mcing.webhookServiceName" $root) }}
{{- $_ := set .clientConfig.service "namespace" $root.Release.Namespace }}
{{- if and (not $root.Values.webhook.certManager.enabled) $root.Values.webhook.caBundle }}
{{- $_ := set .clientConfig "caBundle" $root.Values.webhook.caBundle }}
{{- end }}
{{- end }}
{{- toYaml $config }}
{{- end }}
