/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	vexv1alpha1 "github.com/pratyush-sngh/vex-operator/api/v1alpha1"
)

const (
	configFileName = "vex.conf"
	configMountDir = "/etc/vex"
	dataMountDir   = "/data"
	vexPortName    = "vex"
	metricsName    = "metrics"
)

// VexInstanceReconciler reconciles a VexInstance object.
type VexInstanceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=vex.dev,resources=vexinstances,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=vex.dev,resources=vexinstances/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=vex.dev,resources=vexinstances/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=configmaps;services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete

func (r *VexInstanceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var instance vexv1alpha1.VexInstance
	if err := r.Get(ctx, req.NamespacedName, &instance); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if err := r.reconcileConfigMap(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileService(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileHeadlessService(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileStatefulSet(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcilePodDisruptionBudget(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.updateStatus(ctx, &instance); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("reconciled VexInstance", "name", instance.Name, "namespace", instance.Namespace)
	return ctrl.Result{}, nil
}

func (r *VexInstanceReconciler) reconcileConfigMap(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      configMapName(instance),
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, configMap, func() error {
		if err := controllerutil.SetControllerReference(instance, configMap, r.Scheme); err != nil {
			return err
		}
		configMap.Labels = labels(instance)
		configMap.Data = map[string]string{
			configFileName: renderVexConfig(instance),
		}
		return nil
	})
	return err
}

func (r *VexInstanceReconciler) reconcileService(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      serviceName(instance),
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, service, func() error {
		if err := controllerutil.SetControllerReference(instance, service, r.Scheme); err != nil {
			return err
		}
		service.Labels = labels(instance)
		service.Spec.Type = corev1.ServiceTypeClusterIP
		service.Spec.Selector = selectorLabels(instance)
		service.Spec.Ports = []corev1.ServicePort{
			{
				Name:       vexPortName,
				Port:       port(instance),
				TargetPort: intstr.FromString(vexPortName),
				Protocol:   corev1.ProtocolTCP,
			},
		}
		if instance.Spec.MetricsPort != nil {
			service.Spec.Ports = append(service.Spec.Ports, corev1.ServicePort{
				Name:       metricsName,
				Port:       *instance.Spec.MetricsPort,
				TargetPort: intstr.FromString(metricsName),
				Protocol:   corev1.ProtocolTCP,
			})
		}
		return nil
	})
	return err
}

func (r *VexInstanceReconciler) reconcileHeadlessService(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      headlessServiceName(instance),
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, service, func() error {
		if err := controllerutil.SetControllerReference(instance, service, r.Scheme); err != nil {
			return err
		}
		service.Labels = labels(instance)
		service.Spec.ClusterIP = corev1.ClusterIPNone
		service.Spec.Selector = selectorLabels(instance)
		service.Spec.Ports = []corev1.ServicePort{
			{
				Name:       vexPortName,
				Port:       port(instance),
				TargetPort: intstr.FromString(vexPortName),
				Protocol:   corev1.ProtocolTCP,
			},
		}
		return nil
	})
	return err
}

func (r *VexInstanceReconciler) reconcileStatefulSet(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	statefulSet := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      workloadName(instance),
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, statefulSet, func() error {
		if err := controllerutil.SetControllerReference(instance, statefulSet, r.Scheme); err != nil {
			return err
		}

		podLabels := labels(instance)
		replicas := replicas(instance)
		statefulSet.Labels = labels(instance)
		statefulSet.Spec.ServiceName = headlessServiceName(instance)
		statefulSet.Spec.Replicas = &replicas
		statefulSet.Spec.Selector = &metav1.LabelSelector{MatchLabels: selectorLabels(instance)}
		statefulSet.Spec.Template = corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Labels: podLabels,
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{vexContainer(instance)},
				Volumes: []corev1.Volume{
					{
						Name: "config",
						VolumeSource: corev1.VolumeSource{
							ConfigMap: &corev1.ConfigMapVolumeSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: configMapName(instance)},
							},
						},
					},
					{
						Name:         "data",
						VolumeSource: corev1.VolumeSource{},
					},
				},
			},
		}
		statefulSet.Spec.Template.Spec.Volumes = statefulSet.Spec.Template.Spec.Volumes[:1]
		statefulSet.Spec.VolumeClaimTemplates = []corev1.PersistentVolumeClaim{
			{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "data",
					Labels: labels(instance),
				},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: storageSize(instance),
						},
					},
					StorageClassName: instance.Spec.Storage.StorageClassName,
				},
			},
		}
		return nil
	})
	return err
}

func (r *VexInstanceReconciler) reconcilePodDisruptionBudget(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	pdb := &policyv1.PodDisruptionBudget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pdbName(instance),
			Namespace: instance.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, pdb, func() error {
		if err := controllerutil.SetControllerReference(instance, pdb, r.Scheme); err != nil {
			return err
		}
		maxUnavailable := intstr.FromInt(1)
		pdb.Labels = labels(instance)
		pdb.Spec = policyv1.PodDisruptionBudgetSpec{
			MaxUnavailable: &maxUnavailable,
			Selector:       &metav1.LabelSelector{MatchLabels: selectorLabels(instance)},
		}
		return nil
	})
	return err
}

func (r *VexInstanceReconciler) updateStatus(ctx context.Context, instance *vexv1alpha1.VexInstance) error {
	var statefulSet appsv1.StatefulSet
	if err := r.Get(ctx, client.ObjectKey{
		Namespace: instance.Namespace,
		Name:      workloadName(instance),
	}, &statefulSet); err != nil {
		if apierrors.IsNotFound(err) {
			instance.Status.Phase = vexv1alpha1.VexInstancePhasePending
			instance.Status.ServiceName = serviceName(instance)
			apimeta.SetStatusCondition(&instance.Status.Conditions, metav1.Condition{
				Type:               "Ready",
				Status:             metav1.ConditionFalse,
				Reason:             "StatefulSetNotFound",
				Message:            "Waiting for Vex StatefulSet to be created",
				ObservedGeneration: instance.Generation,
			})
			return r.Status().Update(ctx, instance)
		}
		return err
	}

	desired := replicas(instance)
	ready := statefulSet.Status.ReadyReplicas
	phase := vexv1alpha1.VexInstancePhasePending
	status := metav1.ConditionFalse
	reason := "WaitingForReplicas"
	message := fmt.Sprintf("Waiting for Vex pods to become ready: %d/%d ready", ready, desired)
	if ready >= desired {
		phase = vexv1alpha1.VexInstancePhaseReady
		status = metav1.ConditionTrue
		reason = "Ready"
		message = "Vex instance is ready"
	}

	instance.Status.ReadyReplicas = ready
	instance.Status.Phase = phase
	instance.Status.ServiceName = serviceName(instance)
	apimeta.SetStatusCondition(&instance.Status.Conditions, metav1.Condition{
		Type:               "Ready",
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: instance.Generation,
	})

	return r.Status().Update(ctx, instance)
}

func vexContainer(instance *vexv1alpha1.VexInstance) corev1.Container {
	containerPorts := []corev1.ContainerPort{
		{Name: vexPortName, ContainerPort: port(instance), Protocol: corev1.ProtocolTCP},
	}
	if instance.Spec.MetricsPort != nil {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          metricsName,
			ContainerPort: *instance.Spec.MetricsPort,
			Protocol:      corev1.ProtocolTCP,
		})
	}

	args := []string{"--config", configMountDir + "/" + configFileName}
	if instance.Spec.Config.NoPersistence {
		args = append(args, "--no-persistence")
	}

	return corev1.Container{
		Name:            "vex",
		Image:           image(instance),
		ImagePullPolicy: corev1.PullIfNotPresent,
		Args:            args,
		Ports:           containerPorts,
		Resources:       instance.Spec.Resources,
		ReadinessProbe:  tcpProbe(5, 10),
		LivenessProbe:   tcpProbe(15, 20),
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      "config",
				MountPath: configMountDir,
				ReadOnly:  true,
			},
			{
				Name:      "data",
				MountPath: dataMountDir,
			},
		},
	}
}

func tcpProbe(initialDelaySeconds, periodSeconds int32) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			TCPSocket: &corev1.TCPSocketAction{
				Port: intstr.FromString(vexPortName),
			},
		},
		InitialDelaySeconds: initialDelaySeconds,
		PeriodSeconds:       periodSeconds,
		TimeoutSeconds:      2,
		FailureThreshold:    3,
	}
}

func renderVexConfig(instance *vexv1alpha1.VexInstance) string {
	var b strings.Builder
	writeConfigLine(&b, "port", fmt.Sprintf("%d", port(instance)))
	writeConfigLine(&b, "host", "0.0.0.0")
	b.WriteString("reactor\n")
	writeConfigLine(&b, "data-dir", dataMountDir)

	if instance.Spec.Config.MaxMemory != "" {
		writeConfigLine(&b, "maxmemory", instance.Spec.Config.MaxMemory)
	}
	if instance.Spec.Config.EvictionPolicy != "" {
		writeConfigLine(&b, "maxmemory-policy", instance.Spec.Config.EvictionPolicy)
	}
	if instance.Spec.Config.Workers != nil {
		writeConfigLine(&b, "workers", fmt.Sprintf("%d", *instance.Spec.Config.Workers))
	}
	if instance.Spec.Config.MaxClients != nil {
		writeConfigLine(&b, "maxclients", fmt.Sprintf("%d", *instance.Spec.Config.MaxClients))
	}
	if instance.Spec.Config.LogLevel != "" {
		writeConfigLine(&b, "loglevel", instance.Spec.Config.LogLevel)
	}
	return b.String()
}

func writeConfigLine(b *strings.Builder, key, value string) {
	b.WriteString(key)
	b.WriteString(" ")
	b.WriteString(value)
	b.WriteString("\n")
}

func image(instance *vexv1alpha1.VexInstance) string {
	if instance.Spec.Image == "" {
		return "ghcr.io/pratyush-sngh/vex:latest"
	}
	return instance.Spec.Image
}

func replicas(instance *vexv1alpha1.VexInstance) int32 {
	if instance.Spec.Replicas == nil {
		return 1
	}
	return *instance.Spec.Replicas
}

func port(instance *vexv1alpha1.VexInstance) int32 {
	if instance.Spec.Port == nil {
		return 6380
	}
	return *instance.Spec.Port
}

func storageSize(instance *vexv1alpha1.VexInstance) resource.Quantity {
	if instance.Spec.Storage.Size.IsZero() {
		return resource.MustParse("10Gi")
	}
	return instance.Spec.Storage.Size
}

func labels(instance *vexv1alpha1.VexInstance) map[string]string {
	result := selectorLabels(instance)
	result["app.kubernetes.io/managed-by"] = "vex-operator"
	result["app.kubernetes.io/component"] = "database"
	result["app.kubernetes.io/part-of"] = "vex"
	return result
}

func selectorLabels(instance *vexv1alpha1.VexInstance) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":     "vex",
		"app.kubernetes.io/instance": instance.Name,
	}
}

func workloadName(instance *vexv1alpha1.VexInstance) string {
	return instance.Name + "-vex"
}

func serviceName(instance *vexv1alpha1.VexInstance) string {
	return instance.Name + "-vex"
}

func headlessServiceName(instance *vexv1alpha1.VexInstance) string {
	return instance.Name + "-vex-headless"
}

func configMapName(instance *vexv1alpha1.VexInstance) string {
	return instance.Name + "-vex-config"
}

func pdbName(instance *vexv1alpha1.VexInstance) string {
	return instance.Name + "-vex"
}

// SetupWithManager sets up the controller with the Manager.
func (r *VexInstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&vexv1alpha1.VexInstance{}).
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&policyv1.PodDisruptionBudget{}).
		Complete(r)
}
