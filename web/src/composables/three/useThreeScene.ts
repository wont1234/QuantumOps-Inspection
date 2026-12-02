import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import type * as ThreeNamespace from 'three'

export type ThreeSceneMode = 'login' | 'hero' | 'topology'

export interface HealthDistribution {
  healthy: number
  warning: number
  error: number
}

export interface ThreeSceneOptions {
  mode: ThreeSceneMode
  particleCount?: number
  health?: Ref<HealthDistribution>
  enableScrollParallax?: boolean
}

function detectWebGLSupport(canvas: HTMLCanvasElement): boolean {
  try {
    const gl =
      canvas.getContext('webgl2', { antialias: true, alpha: true }) ||
      canvas.getContext('webgl', { antialias: true, alpha: true })
    return Boolean(gl)
  } catch {
    return false
  }
}

function resolveParticleBudget(requested?: number): number {
  if (typeof window === 'undefined') return 800
  const lowEnd =
    window.innerWidth < 1024 ||
    (typeof navigator !== 'undefined' && (navigator.hardwareConcurrency || 8) <= 4)
  const maxAllowed = lowEnd ? 800 : 3000
  const base = requested ?? (lowEnd ? 800 : 1800)
  return Math.max(240, Math.min(base, maxAllowed))
}

export function useThreeScene(
  canvasRef: Ref<HTMLCanvasElement | undefined>,
  options: ThreeSceneOptions
) {
  const webglSupported = ref(true)
  const degraded = ref(false)
  const activeFps = ref(60)
  const isReady = ref(false)

  let rafId = 0
  let isDisposed = false
  let isVisible = true
  let resizeObserver: ResizeObserver | null = null
  let intersectionObserver: IntersectionObserver | null = null

  let rendererRef: ThreeNamespace.WebGLRenderer | null = null
  let sceneRef: ThreeNamespace.Scene | null = null
  let cameraRef: ThreeNamespace.PerspectiveCamera | null = null
  let particlesGeo: ThreeNamespace.BufferGeometry | null = null
  let particlesMat: ThreeNamespace.PointsMaterial | null = null
  let linesGeo: ThreeNamespace.BufferGeometry | null = null
  let linesMat: ThreeNamespace.LineBasicMaterial | null = null
  let coreGeo: ThreeNamespace.BufferGeometry | null = null
  let coreMat: ThreeNamespace.ShaderMaterial | null = null
  let knotGeo: ThreeNamespace.BufferGeometry | null = null
  let knotMat: ThreeNamespace.ShaderMaterial | null = null
  let spriteTex: ThreeNamespace.CanvasTexture | null = null

  const mouseTarget = { x: 0, y: 0 }
  const mouseCurrent = { x: 0, y: 0 }
  let scrollProgress = 0

  let anchorIndices: number[] = []
  let particleVelocities: Float32Array = new Float32Array(0)
  let particleBaseColors: Float32Array = new Float32Array(0)
  let particleAlertMask: Uint8Array = new Uint8Array(0)
  let totalParticles = 0
  let drawnParticles = 0

  const reducedMotion =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

  const createCircleTexture = (THREE: typeof ThreeNamespace): ThreeNamespace.CanvasTexture => {
    const texCanvas = document.createElement('canvas')
    texCanvas.width = 64
    texCanvas.height = 64
    const ctx = texCanvas.getContext('2d')
    if (ctx) {
      const grad = ctx.createRadialGradient(32, 32, 2, 32, 32, 30)
      grad.addColorStop(0, 'rgba(255, 255, 255, 1)')
      grad.addColorStop(0.45, 'rgba(255, 255, 255, 0.72)')
      grad.addColorStop(1, 'rgba(255, 255, 255, 0)')
      ctx.fillStyle = grad
      ctx.fillRect(0, 0, 64, 64)
    }
    const texture = new THREE.CanvasTexture(texCanvas)
    texture.needsUpdate = true
    return texture
  }

  const applyHealthColors = () => {
    if (!particlesGeo) return
    const colorAttr = particlesGeo.getAttribute('color') as ThreeNamespace.BufferAttribute | undefined
    if (!colorAttr) return

    const h = options.health?.value ?? { healthy: 85, warning: 10, error: 5 }
    const totalWeight = Math.max(1, h.healthy + h.warning + h.error)
    const healthyRatio = h.healthy / totalWeight
    const warningRatio = (h.healthy + h.warning) / totalWeight

    const arr = colorAttr.array as Float32Array
    for (let i = 0; i < totalParticles; i++) {
      const ratio = (i % 97) / 97
      const idx3 = i * 3
      if (ratio <= healthyRatio) {
        // Brand Blue / Sky
        const isSky = i % 3 === 0
        arr[idx3] = isSky ? 0.055 : 0.145
        arr[idx3 + 1] = isSky ? 0.647 : 0.388
        arr[idx3 + 2] = isSky ? 0.914 : 0.922
        particleAlertMask[i] = 0
      } else if (ratio <= warningRatio) {
        // Amber Warning
        arr[idx3] = 0.961
        arr[idx3 + 1] = 0.62
        arr[idx3 + 2] = 0.043
        particleAlertMask[i] = 1
      } else {
        // Red Error
        arr[idx3] = 0.937
        arr[idx3 + 1] = 0.267
        arr[idx3 + 2] = 0.267
        particleAlertMask[i] = 2
      }
      particleBaseColors[idx3] = arr[idx3]
      particleBaseColors[idx3 + 1] = arr[idx3 + 1]
      particleBaseColors[idx3 + 2] = arr[idx3 + 2]
    }
    colorAttr.needsUpdate = true
  }

  const handlePointerMove = (e: PointerEvent) => {
    const nx = (e.clientX / Math.max(1, window.innerWidth)) * 2 - 1
    const ny = -((e.clientY / Math.max(1, window.innerHeight)) * 2 - 1)
    mouseTarget.x = nx
    mouseTarget.y = ny
  }

  const handleScroll = () => {
    if (options.enableScrollParallax === false) return
    const maxScroll = Math.max(1, document.documentElement.scrollHeight - window.innerHeight)
    scrollProgress = Math.min(1, Math.max(0, window.scrollY / maxScroll))
  }

  const updateSize = () => {
    const canvas = canvasRef.value
    if (!canvas || !rendererRef || !cameraRef) return
    const rect = canvas.getBoundingClientRect()
    const width = Math.max(1, Math.floor(rect.width))
    const height = Math.max(1, Math.floor(rect.height))
    cameraRef.aspect = width / height
    cameraRef.updateProjectionMatrix()
    rendererRef.setSize(width, height, false)
  }

  const cleanup = () => {
    isDisposed = true
    if (rafId) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    resizeObserver?.disconnect()
    resizeObserver = null
    intersectionObserver?.disconnect()
    intersectionObserver = null
    window.removeEventListener('pointermove', handlePointerMove)
    window.removeEventListener('scroll', handleScroll)

    particlesGeo?.dispose()
    particlesMat?.dispose()
    linesGeo?.dispose()
    linesMat?.dispose()
    coreGeo?.dispose()
    coreMat?.dispose()
    knotGeo?.dispose()
    knotMat?.dispose()
    spriteTex?.dispose()
    rendererRef?.dispose()

    particlesGeo = null
    particlesMat = null
    linesGeo = null
    linesMat = null
    coreGeo = null
    coreMat = null
    knotGeo = null
    knotMat = null
    spriteTex = null
    rendererRef = null
    sceneRef = null
    cameraRef = null
  }

  const init = async () => {
    const canvas = canvasRef.value
    if (!canvas) return

    if (!detectWebGLSupport(canvas)) {
      webglSupported.value = false
      return
    }

    const THREE = await import('three')
    if (isDisposed || !canvasRef.value) return

    let renderer: ThreeNamespace.WebGLRenderer
    try {
      renderer = new THREE.WebGLRenderer({
        canvas,
        alpha: true,
        antialias: true,
        powerPreference: 'high-performance'
      })
    } catch {
      webglSupported.value = false
      return
    }

    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
    renderer.setClearColor(0x000000, 0)
    rendererRef = renderer

    const scene = new THREE.Scene()
    sceneRef = scene

    const rect = canvas.getBoundingClientRect()
    const camera = new THREE.PerspectiveCamera(
      48,
      Math.max(1, rect.width) / Math.max(1, rect.height),
      0.1,
      200
    )
    const baseCameraZ = options.mode === 'hero' ? 32 : options.mode === 'topology' ? 38 : 34
    camera.position.set(0, 0, baseCameraZ)
    cameraRef = camera

    updateSize()

    // 1. Particle Field (Foreground / Midground / Background depth layers)
    totalParticles = resolveParticleBudget(options.particleCount)
    drawnParticles = totalParticles
    const positions = new Float32Array(totalParticles * 3)
    const colors = new Float32Array(totalParticles * 3)
    particleBaseColors = new Float32Array(totalParticles * 3)
    particleVelocities = new Float32Array(totalParticles * 3)
    particleAlertMask = new Uint8Array(totalParticles)

    const spreadX = options.mode === 'hero' ? 46 : 42
    const spreadY = options.mode === 'hero' ? 24 : 30

    for (let i = 0; i < totalParticles; i++) {
      const layer = i % 3 // 0: background, 1: midground, 2: foreground
      const zRange = layer === 0 ? -24 : layer === 1 ? -6 : 8
      const idx3 = i * 3
      positions[idx3] = (Math.random() - 0.5) * spreadX
      positions[idx3 + 1] = (Math.random() - 0.5) * spreadY
      positions[idx3 + 2] = zRange + (Math.random() - 0.5) * 10

      particleVelocities[idx3] = (Math.random() - 0.5) * 0.014
      particleVelocities[idx3 + 1] = (Math.random() - 0.5) * 0.012
      particleVelocities[idx3 + 2] = (Math.random() - 0.5) * 0.008
    }

    particlesGeo = new THREE.BufferGeometry()
    particlesGeo.setAttribute('position', new THREE.BufferAttribute(positions, 3))
    particlesGeo.setAttribute('color', new THREE.BufferAttribute(colors, 3))
    applyHealthColors()

    spriteTex = createCircleTexture(THREE)
    particlesMat = new THREE.PointsMaterial({
      size: options.mode === 'hero' ? 0.52 : 0.46,
      map: spriteTex,
      vertexColors: true,
      transparent: true,
      opacity: 0.6,
      depthWrite: false
    })

    const points = new THREE.Points(particlesGeo, particlesMat)
    scene.add(points)

    // 2. Proximity Network LineSegments across core anchor nodes (<= 110 anchors for >=55fps)
    const anchorCount = Math.min(110, Math.floor(totalParticles * 0.12))
    anchorIndices = Array.from({ length: anchorCount }, (_, idx) =>
      Math.floor((idx * totalParticles) / Math.max(1, anchorCount))
    )
    const maxSegments = anchorCount * 6
    const linePositions = new Float32Array(maxSegments * 6)
    linesGeo = new THREE.BufferGeometry()
    linesGeo.setAttribute('position', new THREE.BufferAttribute(linePositions, 3))
    linesGeo.setDrawRange(0, 0)

    linesMat = new THREE.LineBasicMaterial({
      color: 0x2563eb,
      transparent: true,
      opacity: 0.1,
      depthWrite: false
    })
    const lineSegments = new THREE.LineSegments(linesGeo, linesMat)
    scene.add(lineSegments)

    // 3. Floating Control Plane Geometries with Fresnel Edge Glow
    const fresnelVertexShader = `
      varying vec3 vNormalWorld;
      varying vec3 vViewDir;
      void main() {
        vec4 worldPos = modelMatrix * vec4(position, 1.0);
        vNormalWorld = normalize(mat3(modelMatrix) * normal);
        vViewDir = normalize(cameraPosition - worldPos.xyz);
        gl_Position = projectionMatrix * viewMatrix * worldPos;
      }
    `
    const fresnelFragmentShader = `
      uniform vec3 uColor;
      uniform float uOpacity;
      varying vec3 vNormalWorld;
      varying vec3 vViewDir;
      void main() {
        float fresnel = pow(1.0 - abs(dot(normalize(vNormalWorld), normalize(vViewDir))), 2.2);
        float alpha = clamp(uOpacity * (0.28 + fresnel * 0.9), 0.08, 0.72);
        gl_FragColor = vec4(uColor, alpha);
      }
    `

    const baseGroupX = options.mode === 'hero' ? 11 : options.mode === 'login' ? 10 : 0
    const baseGroupY = options.mode === 'login' ? -8 : 0.5
    const controlGroup = new THREE.Group()
    controlGroup.position.set(baseGroupX, baseGroupY, -2)
    if (options.mode === 'login') {
      controlGroup.scale.setScalar(1.25)
    }

    coreGeo = new THREE.IcosahedronGeometry(options.mode === 'hero' ? 5.8 : 6.4, 1)
    coreMat = new THREE.ShaderMaterial({
      uniforms: {
        uColor: { value: new THREE.Color('#2563EB') },
        uOpacity: { value: 0.26 }
      },
      vertexShader: fresnelVertexShader,
      fragmentShader: fresnelFragmentShader,
      wireframe: true,
      transparent: true,
      depthWrite: false
    })
    const coreMesh = new THREE.Mesh(coreGeo, coreMat)
    controlGroup.add(coreMesh)

    knotGeo = new THREE.TorusKnotGeometry(options.mode === 'hero' ? 3.1 : 3.4, 0.75, 48, 8)
    knotMat = new THREE.ShaderMaterial({
      uniforms: {
        uColor: { value: new THREE.Color('#0EA5E9') },
        uOpacity: { value: 0.2 }
      },
      vertexShader: fresnelVertexShader,
      fragmentShader: fresnelFragmentShader,
      wireframe: true,
      transparent: true,
      depthWrite: false
    })
    const knotMesh = new THREE.Mesh(knotGeo, knotMat)
    controlGroup.add(knotMesh)

    scene.add(controlGroup)

    // Observers & Listeners
    window.addEventListener('pointermove', handlePointerMove, { passive: true })
    window.addEventListener('scroll', handleScroll, { passive: true })

    resizeObserver = new ResizeObserver(() => {
      updateSize()
    })
    resizeObserver.observe(canvas)

    intersectionObserver = new IntersectionObserver(
      (entries) => {
        isVisible = entries.some((entry) => entry.isIntersecting)
      },
      { threshold: 0.01 }
    )
    intersectionObserver.observe(canvas)

    isReady.value = true

    // Reduced motion: render one crisp static frame and stop
    if (reducedMotion) {
      renderer.render(scene, camera)
      return
    }

    let prevTime = performance.now()
    let fpsAccumulator = 0
    let fpsFrames = 0
    let lowFpsStreak = 0
    let elapsedTotal = 0

    const animate = (now: number) => {
      if (isDisposed) return
      rafId = requestAnimationFrame(animate)

      if (document.hidden || !isVisible) {
        prevTime = now
        return
      }

      const dt = Math.min((now - prevTime) / 1000, 0.05)
      prevTime = now
      elapsedTotal += dt

      // Adaptive FPS Guard (< 45 fps sustained -> reduce particle draw count)
      if (dt > 0) {
        fpsAccumulator += 1 / dt
        fpsFrames += 1
        if (fpsFrames >= 40) {
          const avg = fpsAccumulator / fpsFrames
          activeFps.value = Math.round(avg)
          if (avg < 45 && !degraded.value && particlesGeo) {
            lowFpsStreak += 1
            if (lowFpsStreak >= 2) {
              drawnParticles = Math.max(400, Math.floor(totalParticles * 0.55))
              particlesGeo.setDrawRange(0, drawnParticles)
              degraded.value = true
            }
          } else {
            lowFpsStreak = 0
          }
          fpsAccumulator = 0
          fpsFrames = 0
        }
      }

      // Camera Parallax Lerp (0.05) + Scroll Z Push
      mouseCurrent.x += (mouseTarget.x - mouseCurrent.x) * 0.05
      mouseCurrent.y += (mouseTarget.y - mouseCurrent.y) * 0.05
      camera.position.x = mouseCurrent.x * 2.8
      camera.position.y = mouseCurrent.y * 1.8
      camera.position.z = baseCameraZ - scrollProgress * 6.5
      camera.lookAt(0, 0, 0)

      // Control Plane float & rotation
      controlGroup.rotation.y += dt * 0.14
      controlGroup.rotation.x = Math.sin(elapsedTotal * 0.45) * 0.14
      controlGroup.position.y = baseGroupY + Math.sin(elapsedTotal * 0.9) * 0.55
      knotMesh.rotation.z -= dt * 0.22

      // Particle drift & error pulse
      if (particlesGeo) {
        const posAttr = particlesGeo.getAttribute('position') as ThreeNamespace.BufferAttribute
        const posArr = posAttr.array as Float32Array
        const colorAttr = particlesGeo.getAttribute('color') as ThreeNamespace.BufferAttribute
        const colArr = colorAttr.array as Float32Array

        const halfX = spreadX * 0.5
        const halfY = spreadY * 0.5
        for (let i = 0; i < drawnParticles; i++) {
          const idx3 = i * 3
          posArr[idx3] += particleVelocities[idx3]
          posArr[idx3 + 1] += particleVelocities[idx3 + 1]
          posArr[idx3 + 2] += particleVelocities[idx3 + 2]

          if (posArr[idx3] > halfX) posArr[idx3] = -halfX
          else if (posArr[idx3] < -halfX) posArr[idx3] = halfX

          if (posArr[idx3 + 1] > halfY) posArr[idx3 + 1] = -halfY
          else if (posArr[idx3 + 1] < -halfY) posArr[idx3 + 1] = halfY

          // Error particles gently pulse brightness
          if (particleAlertMask[i] === 2) {
            const pulse = 0.65 + 0.35 * Math.sin(elapsedTotal * 5 + i)
            colArr[idx3] = particleBaseColors[idx3] * pulse
            colArr[idx3 + 1] = particleBaseColors[idx3 + 1] * pulse
            colArr[idx3 + 2] = particleBaseColors[idx3 + 2] * pulse
          }
        }
        posAttr.needsUpdate = true
        colorAttr.needsUpdate = true

        // Update proximity network lines across core anchors
        if (linesGeo) {
          const lineAttr = linesGeo.getAttribute('position') as ThreeNamespace.BufferAttribute
          const lArr = lineAttr.array as Float32Array
          let vertexCount = 0
          const thresholdSq = 68

          for (let a = 0; a < anchorIndices.length && vertexCount < maxSegments * 2; a++) {
            const iA = anchorIndices[a] * 3
            const ax = posArr[iA]
            const ay = posArr[iA + 1]
            const az = posArr[iA + 2]
            for (let b = a + 1; b < anchorIndices.length && vertexCount < maxSegments * 2; b++) {
              const iB = anchorIndices[b] * 3
              const dx = ax - posArr[iB]
              const dy = ay - posArr[iB + 1]
              const dz = az - posArr[iB + 2]
              if (dx * dx + dy * dy + dz * dz < thresholdSq) {
                const offset = vertexCount * 3
                lArr[offset] = ax
                lArr[offset + 1] = ay
                lArr[offset + 2] = az
                lArr[offset + 3] = posArr[iB]
                lArr[offset + 4] = posArr[iB + 1]
                lArr[offset + 5] = posArr[iB + 2]
                vertexCount += 2
              }
            }
          }
          linesGeo.setDrawRange(0, vertexCount)
          lineAttr.needsUpdate = true
        }
      }

      renderer.render(scene, camera)
    }

    rafId = requestAnimationFrame(animate)
  }

  if (options.health) {
    watch(
      options.health,
      () => {
        applyHealthColors()
      },
      { deep: true }
    )
  }

  onMounted(() => {
    void init()
  })

  onBeforeUnmount(() => {
    cleanup()
  })

  return {
    webglSupported,
    degraded,
    activeFps,
    isReady
  }
}
