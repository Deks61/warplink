import { useEffect, useRef, useState } from 'react';

interface AuroraWebGLProps {
  /** Pause shader animation (e.g., while streaming a game). */
  paused?: boolean;
  /** Subtle mode for secondary intensity. */
  intensity?: 'idle' | 'hosting' | 'streaming';
}

const VERT_SRC = `#version 300 es
in vec2 a_pos;
out vec2 v_uv;
void main() {
  v_uv = a_pos * 0.5 + 0.5;
  gl_Position = vec4(a_pos, 0.0, 1.0);
}`;

const FRAG_SRC = `#version 300 es
precision mediump float;
in vec2 v_uv;
out vec4 outColor;

uniform float u_time;
uniform vec2 u_res;
uniform vec3 u_c1;
uniform vec3 u_c2;
uniform vec3 u_c3;
uniform float u_alpha;

float hash(vec2 p) {
  return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453123);
}

float noise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  return mix(
    mix(hash(i + vec2(0.0, 0.0)), hash(i + vec2(1.0, 0.0)), u.x),
    mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), u.x),
    u.y
  );
}

float fbm(vec2 p) {
  float v = 0.0;
  float a = 0.5;
  for (int i = 0; i < 4; i++) {
    v += a * noise(p);
    p *= 2.04;
    a *= 0.5;
  }
  return v;
}

void main() {
  vec2 uv = v_uv;
  float aspect = u_res.x / max(u_res.y, 1.0);
  vec2 p = vec2((uv.x - 0.5) * aspect, uv.y - 0.5);

  float t = u_time * 0.14;
  float n1 = fbm(vec2(p.x * 1.15 + t, p.y * 1.6 - t * 0.6));
  float n2 = fbm(vec2(p.x * 1.4 - t * 0.7, p.y * 1.2 + n1 * 0.85));

  // Concentrate aurora in the upper horizon
  float topMask = smoothstep(-0.35, 0.65, uv.y);
  float band = smoothstep(0.28, 0.82, n2) * topMask;

  vec3 col = mix(u_c1, u_c2, smoothstep(0.15, 0.85, uv.x + (n1 - 0.5) * 0.45));
  col = mix(col, u_c3, smoothstep(0.45, 0.95, n1) * 0.55);

  // Subtle dark obsidian vignette
  float glow = band * u_alpha;
  vec3 bg = vec3(0.027, 0.031, 0.039); // #07080a
  vec3 finalCol = bg + col * glow;
  outColor = vec4(finalCol, 1.0);
}`;

function compileShader(gl: WebGL2RenderingContext, type: number, src: string): WebGLShader | null {
  const sh = gl.createShader(type);
  if (!sh) return null;
  gl.shaderSource(sh, src);
  gl.compileShader(sh);
  if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) {
    gl.deleteShader(sh);
    return null;
  }
  return sh;
}

const PALETTES: Record<NonNullable<AuroraWebGLProps['intensity']>, [[number, number, number], [number, number, number], [number, number, number], number]> = {
  idle: [
    [0.39, 0.40, 0.95], // Indigo #6366f1
    [0.24, 0.81, 0.56], // Emerald #3ecf8e
    [1.00, 0.39, 0.39], // Crimson #ff6363
    0.26,
  ],
  hosting: [
    [1.00, 0.39, 0.39], // Crimson live
    [0.39, 0.40, 0.95], // Indigo
    [0.96, 0.62, 0.04], // Amber
    0.32,
  ],
  streaming: [
    [0.24, 0.81, 0.56], // Emerald P2P
    [0.08, 0.72, 0.65], // Teal
    [0.39, 0.40, 0.95], // Indigo
    0.22,
  ],
};

/**
 * React Bits-inspired procedural WebGL2 Aurora background.
 * Zero heavy dependencies, capped at ~30fps, auto-pauses when hidden or streaming.
 */
export function AuroraWebGL({ paused = false, intensity = 'idle' }: AuroraWebGLProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [fallback, setFallback] = useState(false);
  const intensityRef = useRef(intensity);
  intensityRef.current = intensity;

  useEffect(() => {
    const prefersReduced =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced) {
      setFallback(true);
      return;
    }

    const canvas = canvasRef.current;
    if (!canvas) return;
    const gl = canvas.getContext('webgl2', { alpha: false, antialias: false, powerPreference: 'low-power' });
    if (!gl) {
      setFallback(true);
      return;
    }

    const vs = compileShader(gl, gl.VERTEX_SHADER, VERT_SRC);
    const fs = compileShader(gl, gl.FRAGMENT_SHADER, FRAG_SRC);
    if (!vs || !fs) {
      setFallback(true);
      return;
    }

    const prog = gl.createProgram();
    if (!prog) {
      setFallback(true);
      return;
    }
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) {
      setFallback(true);
      return;
    }

    const buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);

    const aPos = gl.getAttribLocation(prog, 'a_pos');
    const uTime = gl.getUniformLocation(prog, 'u_time');
    const uRes = gl.getUniformLocation(prog, 'u_res');
    const uC1 = gl.getUniformLocation(prog, 'u_c1');
    const uC2 = gl.getUniformLocation(prog, 'u_c2');
    const uC3 = gl.getUniformLocation(prog, 'u_c3');
    const uAlpha = gl.getUniformLocation(prog, 'u_alpha');

    gl.useProgram(prog);
    gl.enableVertexAttribArray(aPos);
    gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

    const resize = () => {
      // Half-res render for crisp smooth blur and near-zero GPU cost
      const dpr = Math.min(window.devicePixelRatio || 1, 1) * 0.5;
      const w = Math.max(240, Math.floor(window.innerWidth * dpr));
      const h = Math.max(160, Math.floor(window.innerHeight * dpr));
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
        gl.viewport(0, 0, w, h);
      }
    };
    resize();
    window.addEventListener('resize', resize);

    let raf = 0;
    let lastDraw = 0;
    const start = performance.now();

    const draw = (now: number) => {
      raf = requestAnimationFrame(draw);
      if (paused || document.hidden) return;
      if (now - lastDraw < 33) return; // ~30 fps cap
      lastDraw = now;

      const [c1, c2, c3, alpha] = PALETTES[intensityRef.current];
      gl.uniform1f(uTime, (now - start) / 1000);
      gl.uniform2f(uRes, canvas.width, canvas.height);
      gl.uniform3f(uC1, c1[0], c1[1], c1[2]);
      gl.uniform3f(uC2, c2[0], c2[1], c2[2]);
      gl.uniform3f(uC3, c3[0], c3[1], c3[2]);
      gl.uniform1f(uAlpha, alpha);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    };

    // Draw one initial frame even if paused
    const [c1, c2, c3, alpha] = PALETTES[intensityRef.current];
    gl.uniform1f(uTime, 0);
    gl.uniform2f(uRes, canvas.width, canvas.height);
    gl.uniform3f(uC1, c1[0], c1[1], c1[2]);
    gl.uniform3f(uC2, c2[0], c2[1], c2[2]);
    gl.uniform3f(uC3, c3[0], c3[1], c3[2]);
    gl.uniform1f(uAlpha, alpha);
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);

    if (!paused) {
      raf = requestAnimationFrame(draw);
    }

    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener('resize', resize);
      gl.deleteBuffer(buf);
      gl.deleteProgram(prog);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
    };
  }, [paused]);

  return (
    <div className="pointer-events-none fixed inset-0 overflow-hidden z-0" aria-hidden>
      {!fallback ? (
        <canvas ref={canvasRef} className="w-full h-full opacity-95" />
      ) : (
        <>
          <div className="animate-aurora-css-1 absolute -top-44 left-[12%] w-[520px] h-[360px] rounded-full bg-indigo/20 blur-[110px]" />
          <div className="animate-aurora-css-2 absolute -top-32 right-[10%] w-[460px] h-[340px] rounded-full bg-emerald/15 blur-[105px]" />
        </>
      )}
      <div className="hud-grid-bg absolute inset-0" />
    </div>
  );
}
