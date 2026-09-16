"""
应用配置模块
管理环境变量等所有配置项
"""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    """应用设置类"""

    # 应用配置
    app_name: str
    app_version: str
    debug: bool

    class Config:
        env_file = ".env"
        env_file_encoding = "utf-8"


# 全局配置实例
settings = Settings()
