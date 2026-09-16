"""
应用程序主入口
"""
from fastapi import FastAPI

from app.api import param_classifier, anomaly_detection

# 创建 FastAPI 应用实例
app = FastAPI(
    title="遥测数据智能分析服务",
    description="提供基于AI的卫星遥测数据异常检测、参数分类等高级分析功能。",
    version="1.0.0",
)

# 包含参数分类功能的路由
app.include_router(param_classifier.router, prefix="/analysis-hub")
# 包含智能异常检测功能的路由
app.include_router(anomaly_detection.router, prefix="/analysis-hub")


@app.get("/", tags=["根路径"])
def read_root():
    """根路径，返回欢迎信息。"""
    return {"message": "欢迎使用遥测数据智能分析服务"}


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="localhost", port=8000)
