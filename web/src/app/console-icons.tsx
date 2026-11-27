import grafanaIcon from 'devicon/icons/grafana/grafana-original.svg'
import javaIcon from 'devicon/icons/java/java-original.svg'
import tomcatIcon from 'devicon/icons/tomcat/tomcat-original.svg'
import linuxIcon from 'devicon/icons/linux/linux-plain.svg'
import html5Icon from 'devicon/icons/html5/html5-original.svg'
import redisIcon from 'devicon/icons/redis/redis-original.svg'
import rabbitmqIcon from 'devicon/icons/rabbitmq/rabbitmq-original.svg'
import mysqlIcon from 'devicon/icons/mysql/mysql-original.svg'
import postgresqlIcon from 'devicon/icons/postgresql/postgresql-original.svg'
import nginxIcon from 'devicon/icons/nginx/nginx-original.svg'
import filezillaIcon from 'devicon/icons/filezilla/filezilla-original.svg'
import traefikIcon from 'devicon/icons/traefikproxy/traefikproxy-original.svg'
import cloudflareIcon from 'devicon/icons/cloudflare/cloudflare-original.svg'
import consulIcon from 'devicon/icons/consul/consul-original.svg'
import bashIcon from 'devicon/icons/bash/bash-original.svg'
import gitIcon from 'devicon/icons/git/git-original.svg'
import yamlIcon from 'devicon/icons/yaml/yaml-original.svg'

const DEVICON_MAP: Record<string, string> = {
  Machine: grafanaIcon,
  JarMaster: javaIcon,
  WarManage: tomcatIcon,
  NativeService: linuxIcon,
  StaticDepoly: html5Icon,
  Redis: redisIcon,
  RabbitMQ: rabbitmqIcon,
  MySQL: mysqlIcon,
  PostgreSQL: postgresqlIcon,
  Nginx: nginxIcon,
  File: filezillaIcon,
  DynamicProxy: traefikIcon,
  FireWall: cloudflareIcon,
  Service: consulIcon,
  WebSSH: bashIcon,
  Groups: gitIcon,
  Manage: yamlIcon,
}

export function ConsoleIcon({ tag, size = 16, fallbackIcon }: { tag: string; size?: number; fallbackIcon?: string }) {
  const src = DEVICON_MAP[tag]
  if (!src) {
    return fallbackIcon ? <i className={`bi ${fallbackIcon}`} /> : null
  }
  return (
    <img
      src={src}
      alt=""
      aria-hidden="true"
      className="console-devicon"
      style={{ width: size, height: size }}
    />
  )
}
