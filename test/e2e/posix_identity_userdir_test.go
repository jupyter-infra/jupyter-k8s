//go:build e2e
// +build e2e

/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package e2e

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/jupyter-infra/jupyter-k8s/internal/controller"
	"github.com/jupyter-infra/jupyter-k8s/test/utils"
)

// Private and shared storage on one file system shared by every user of a namespace, as jupyter-deploy
// lays out EFS: users/<uid>, each user's own directory, mounted through the subPath template
// users/{{ .User.Uid }} and created by the template's init container, so that no workspace container
// mounts users/ itself, and namespaces/<namespace>, the team's.
var _ = Describe("POSIX Identity User Directories", Ordered, func() {
	const (
		subgroup     = "userdir"
		namespace    = "posix-udir-team"
		alice        = "posix-udir-alice"
		bob          = "posix-udir-bob"
		carol        = "posix-udir-carol"
		namespaceGID = "2130706530"
		// squatterUID owns the entry another user created for carol.
		squatterUID  = "2147000999"
		fsClaim      = "posix-udir-fs"
		adminPod     = "posix-udir-admin"
		privateMount = "/home/jovyan/private"
		sharedMount  = "/home/jovyan/shared"
		usersRoot    = "/fs/users"
		// initContainer is the private template's init container creating the user's directory.
		initContainer = "private-dir"
	)

	var alicePod, bobPod, sharedPod, aliceUID, bobUID string

	// adminExec runs a shell script as root at the file system's root; retried, so it must be idempotent.
	adminExec := func(script string) string {
		GinkgoHelper()
		var output string
		Eventually(func(g Gomega) {
			var err error
			output, err = utils.Run(exec.Command("kubectl", "exec", adminPod, "-n", namespace, "-c", "admin",
				"--", "sh", "-c", script))
			g.Expect(err).NotTo(HaveOccurred(), output)
		}, 60*time.Second, 2*time.Second).Should(Succeed())
		return strings.TrimSpace(output)
	}

	// mountRoots returns the directory of its file system each mount of the workspace container shows
	// (the fourth field of /proc/self/mountinfo), by mount point.
	mountRoots := func(podName string) map[string]string {
		GinkgoHelper()
		roots := map[string]string{}
		for _, line := range strings.Split(posixExecOutput(podName, namespace, "cat", "/proc/self/mountinfo"), "\n") {
			if fields := strings.Fields(line); len(fields) > 4 {
				roots[fields[4]] = fields[3]
			}
		}
		return roots
	}

	// expectNoUsersRoot checks that no mount of the workspace container shows users/ itself.
	expectNoUsersRoot := func(podName string) {
		GinkgoHelper()
		for mountPoint, root := range mountRoots(podName) {
			Expect(root).NotTo(HaveSuffix("/users"), "mount %s shows the users directory", mountPoint)
		}
	}

	// kubectlAs runs an idempotent kubectl command as a user of the namespace, retried: the API server
	// can return transient errors on a loaded CI node.
	kubectlAs := func(user string, args ...string) {
		GinkgoHelper()
		args = append(args, "--as="+user, "--as-group="+posixUsersGroup)
		Eventually(func(g Gomega) {
			output, err := utils.Run(exec.Command("kubectl", args...))
			g.Expect(err).NotTo(HaveOccurred(), output)
		}, 60*time.Second, 2*time.Second).Should(Succeed())
	}

	workspacePod := func(workspace string) string {
		GinkgoHelper()
		var podName string
		Eventually(func(g Gomega) {
			output, err := kubectlGetByLabels("pod", fmt.Sprintf("%s=%s", WorkspaceLabelName, workspace), namespace,
				`{range .items[*]}{.metadata.name} {.metadata.deletionTimestamp}{"\n"}{end}`)
			g.Expect(err).NotTo(HaveOccurred())
			var live []string
			for _, line := range strings.Split(output, "\n") {
				if fields := strings.Fields(line); len(fields) == 1 {
					live = append(live, fields[0])
				}
			}
			g.Expect(live).To(HaveLen(1), output)
			podName = live[0]
		}, 2*time.Minute, 2*time.Second).Should(Succeed())
		return podName
	}

	BeforeAll(func() {
		posixApplyBase(subgroup, "shared-fs", "admin")
		WaitForPVCBinding(fsClaim, namespace)

		By("scaffolding the file system as root, as jupyter-deploy's EFS access points do")
		// The admin pod scaffolds in its init container (see admin.yaml), so it turns ready once done.
		Eventually(func(g Gomega) {
			ready, err := kubectlGet("pod", adminPod, namespace, "{.status.containerStatuses[?(@.name=='admin')].ready}")
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(ready).To(Equal(valueTrue))
		}, 3*time.Minute, 2*time.Second).Should(Succeed())

		By("creating the workspaces")
		Expect(posixCreateAs(subgroup, "alice-private-workspace", alice)).To(Succeed())
		Expect(posixCreateAs(subgroup, "bob-private-workspace", bob)).To(Succeed())
		Expect(posixCreateAs(subgroup, "alice-shared-workspace", alice)).To(Succeed())
		Expect(posixCreateAs(subgroup, "carol-private-workspace", carol)).To(Succeed())
		aliceUID = posixWorkspaceUID("alice-private", namespace)
		bobUID = posixWorkspaceUID("bob-private", namespace)

		if isUsingFinch() {
			return
		}
		alicePod = posixReadyPod("alice-private", namespace, fsClaim)
		bobPod = posixReadyPod("bob-private", namespace, fsClaim)
		sharedPod = posixReadyPod("alice-shared", namespace, fsClaim)
	})

	AfterAll(func() {
		_, _ = utils.Run(exec.Command("kubectl", "delete", "pod", adminPod, "-n", namespace,
			"--ignore-not-found", "--wait=true", "--timeout=60s"))
		cleanupPosixIdentityTest([]string{namespace}, []string{alice, bob, carol})
		_, _ = utils.Run(exec.Command("kubectl", "delete", "pv", fsClaim, "--ignore-not-found",
			"--wait=true", "--timeout=60s"))
	})

	Context("Admission", func() {
		It("rejects a workspace that mounts users/ instead of its owner's directory", func() {
			_, err := posixCreateOutputAs(subgroup, "root-mount-workspace", bob, "--dry-run=server")
			Expect(err).To(MatchError(ContainSubstring("does not allow overriding its defaultVolumes")))
		})

		It("rejects a shared workspace that adds the users' volume", func() {
			_, err := posixCreateOutputAs(subgroup, "shared-with-private-workspace", alice, "--dry-run=server")
			Expect(err).To(MatchError(ContainSubstring("does not allow secondary storage volumes")))
		})

		It("rejects a subPath template in a workspace's own volumes", func() {
			_, err := posixCreateOutputAs(subgroup, "templated-subpath-workspace", bob, "--dry-run=server")
			Expect(err).To(MatchError(ContainSubstring("spec.volumes[0].subPath")))
		})
	})

	Context("Private directories", Ordered, func() {
		BeforeEach(func() {
			if isUsingFinch() {
				Skip("exec-based file access checks (Finch has known cgroup access issues)")
			}
		})

		It("creates each user's directory before the workspace starts, owned by the user and closed to others", func() {
			for _, uid := range []string{aliceUID, bobUID} {
				Expect(adminExec(fmt.Sprintf("stat -c '%%u %%a' %s/%s", usersRoot, uid))).To(Equal(uid + " 700"))
			}
			Expect(posixExecOutput(alicePod, namespace, "stat", "-c", "%u %a", privateMount)).To(Equal(aliceUID + " 700"))
			Expect(posixExecOutput(bobPod, namespace, "stat", "-c", "%u %a", privateMount)).To(Equal(bobUID + " 700"))
		})

		It("mounts each user's own directory, and users/ in no workspace", func() {
			Expect(mountRoots(alicePod)).To(HaveKeyWithValue(privateMount, HaveSuffix("/users/"+aliceUID)))
			Expect(mountRoots(bobPod)).To(HaveKeyWithValue(privateMount, HaveSuffix("/users/"+bobUID)))
			for _, pod := range []string{alicePod, bobPod, sharedPod} {
				expectNoUsersRoot(pod)
			}
		})

		It("keeps each user's files to themselves", func() {
			By("writing a file to ~/private as alice")
			posixExecOutput(alicePod, namespace, "sh", "-c", "echo alice > "+privateMount+"/notes.txt")
			Expect(adminExec(fmt.Sprintf("cat %s/%s/notes.txt", usersRoot, aliceUID))).To(Equal("alice"))

			By("finding nothing of it in bob's ~/private")
			Expect(posixExecOutput(bobPod, namespace, "ls", "-A", privateMount)).NotTo(ContainSubstring("notes.txt"))
			expectExecOutput(bobPod, namespace, false, "No such file", "cat", privateMount+"/notes.txt")
		})

		It("gives a shared workspace no private directory", func() {
			expectExecOutput(sharedPod, namespace, false, "No such file", "ls", privateMount)
		})

		It("refuses to start a workspace whose directory another uid created, until an administrator removes it", func() {
			carolUID := posixWorkspaceUID("carol-private", namespace)
			entry := usersRoot + "/" + carolUID

			By("creating carol's entry as another user, as any workspace mounting users/ could")
			adminExec(fmt.Sprintf("mkdir -p %[1]s && chown %[2]s:%[2]s %[1]s && chmod 0700 %[1]s", entry, squatterUID))

			By("starting carol's workspace")
			kubectlAs(carol, "patch", "workspace", "carol-private", "-n", namespace,
				"--type=merge", "-p", `{"spec":{"desiredStatus":"Running"}}`)

			By("failing its init container, naming the other uid, before the workspace container runs")
			pod := workspacePod("carol-private")
			status := fmt.Sprintf("{.status.initContainerStatuses[?(@.name=='%s')]}", initContainer)
			Eventually(func(g Gomega) {
				output, err := kubectlGet("pod", pod, namespace, status)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(ContainSubstring("belongs to uid " + squatterUID))
				running, err := kubectlGet("pod", pod, namespace,
					fmt.Sprintf("{.status.containerStatuses[?(@.name=='%s')].state.running}", controller.PrimaryContainerName))
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(running).To(BeEmpty())
			}, 3*time.Minute, 2*time.Second).Should(Succeed())
			Expect(adminExec("stat -c %u " + entry)).To(Equal(squatterUID))

			By("removing the entry as an administrator: the init container's next attempt creates carol's")
			adminExec("rm -rf " + entry)
			// The kubelet retries the init container with a growing back-off, up to 5 minutes.
			Eventually(func(g Gomega) {
				ready, err := kubectlGet("pod", pod, namespace,
					fmt.Sprintf("{.status.containerStatuses[?(@.name=='%s')].ready}", controller.PrimaryContainerName))
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(ready).To(Equal(valueTrue))
			}, 6*time.Minute, 5*time.Second).Should(Succeed())
			Expect(adminExec(fmt.Sprintf("stat -c '%%u %%a' %s", entry))).To(Equal(carolUID + " 700"))
			Expect(posixExecOutput(pod, namespace, "stat", "-c", "%u", privateMount)).To(Equal(carolUID))
		})
	})

	Context("Team directory", func() {
		BeforeEach(func() {
			if isUsingFinch() {
				Skip("exec-based file access checks (Finch has known cgroup access issues)")
			}
		})

		It("lets teammates share files from their private and shared workspaces", func() {
			notes := sharedMount + "/notes.txt"
			By("writing a file as alice, from her private workspace")
			posixExecOutput(alicePod, namespace, "sh", "-c", fmt.Sprintf("umask 0002 && echo alice > %s", notes))
			Expect(posixExecOutput(alicePod, namespace, "stat", "-c", "%u %g", notes)).To(Equal(aliceUID + " " + namespaceGID))

			// Guarded so a retried exec, whose first attempt did run, does not append twice.
			By("appending to it as bob, a teammate, and as the team from a shared workspace")
			posixExecOutput(bobPod, namespace, "sh", "-c", fmt.Sprintf("grep -qx bob %[1]s || echo bob >> %[1]s", notes))
			posixExecOutput(sharedPod, namespace, "sh", "-c", fmt.Sprintf("grep -qx team %[1]s || echo team >> %[1]s", notes))
			Expect(posixExecOutput(alicePod, namespace, "cat", notes)).To(Equal("alice\nbob\nteam"))

			By("writing as the team from the shared workspace")
			posixExecOutput(sharedPod, namespace, "sh", "-c", fmt.Sprintf("umask 0002 && echo team > %s/team.txt", sharedMount))
			Expect(posixExecOutput(bobPod, namespace, "stat", "-c", "%u %g", sharedMount+"/team.txt")).To(
				Equal(namespaceGID + " " + namespaceGID))
		})
	})

	Context("Persistence", func() {
		BeforeEach(func() {
			if isUsingFinch() {
				Skip("exec-based file access checks (Finch has known cgroup access issues)")
			}
		})

		It("keeps a user's private and team files across workspace delete and recreate", func() {
			posixExecOutput(alicePod, namespace, "sh", "-c", "echo kept > "+privateMount+"/kept.txt")
			posixExecOutput(alicePod, namespace, "sh", "-c", "umask 0002 && echo kept > "+sharedMount+"/alice-kept.txt")

			By("deleting alice's private workspace")
			kubectlAs(alice, "delete", "workspace", "alice-private", "-n", namespace, "--ignore-not-found", "--wait=false")
			WaitForWorkspaceDeletion("alice-private", namespace)
			Expect(adminExec(fmt.Sprintf("cat %s/%s/kept.txt", usersRoot, aliceUID))).To(Equal("kept"))

			By("recreating it: same uid, same directory")
			Expect(posixCreateAs(subgroup, "alice-private-workspace", alice)).To(Succeed())
			Expect(posixWorkspaceUID("alice-private", namespace)).To(Equal(aliceUID))
			alicePod = posixReadyPod("alice-private", namespace, fsClaim)
			Expect(posixExecOutput(alicePod, namespace, "cat", privateMount+"/kept.txt")).To(Equal("kept"))
			Expect(posixExecOutput(alicePod, namespace, "cat", sharedMount+"/alice-kept.txt")).To(Equal("kept"))
		})
	})
})
